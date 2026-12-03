// 我的筆記, hand-edited summaries and read-only share links (migration 0013).
// - PATCH /api/recordings/:id {notes}: the user's own notes (app.ts); summary jobs get them (runner.ts).
// - PATCH /api/summaries/:id {content_md}: replace a finished summary's text (edited_at marks it).
// - POST/DELETE /api/recordings/:id/share: turn the link on (keeps its token, sets whether the transcript shows) or off.
// - GET /s/<token>: public, no sign-in (createWorker serves it before identify): the title, the latest summary and, when
//   allowed, the transcript. Never the notes. A trashed recording's link answers 404 until it is restored.
import { type Env, type Handler, HttpError, first, readJSON } from "./http";

const NOTES_MAX = 20000;
const SUMMARY_MAX = 100000;

/** PATCH body `notes`: string (trimmed, "" = none) or null; anything else is a 400. */
export function parseNotes(v: unknown): string | null {
  if (v === null) return null;
  if (typeof v !== "string") throw new HttpError(400, "notes must be a string or null");
  const n = v.trim();
  if ([...n].length > NOTES_MAX) throw new HttpError(400, `notes: at most ${NOTES_MAX} characters`);
  return n || null;
}

/** What a summary job adds after the transcript, so runners that only read `transcript` still use the notes. */
export const notesBlock = (notes: string | null | undefined) =>
  notes ? `\n\n[使用者在會議中記下的筆記（請一併納入摘要，以筆記為準補充或修正重點）]\n${notes}${notes.includes("⚑") ? FLAG_HINT : ""}` : "";

/** Lines "⚑ mm:ss <caption>" are the Mac app's flag button: moments the user marked as important while it was said. */
const FLAG_HINT = "\n[以「⚑ 時間」開頭的是使用者在會議中特別標記的時刻，後面附的是當下的即時字幕（可能有錯字）。請在摘要裡明確寫出每個標記時刻附近討論的內容，並引用對應的逐字稿時間。]";

const token = () => {
  const b = crypto.getRandomValues(new Uint8Array(18));
  return btoa(String.fromCharCode(...b)).replace(/\+/g, "-").replace(/\//g, "_");
};

export const shareRoutes: [string, RegExp, Handler][] = [
  ["PATCH", /^\/api\/summaries\/(\d+)$/, async (req, env, [sid], _u, _c, uid) => {
    const body = await readJSON<{ content_md?: unknown }>(req);
    const md = typeof body.content_md === "string" ? body.content_md.trim() : "";
    if (!md) throw new HttpError(400, "content_md required");
    if ([...md].length > SUMMARY_MAX) throw new HttpError(400, `content_md: at most ${SUMMARY_MAX} characters`);
    const row = await env.DB.prepare(`UPDATE summaries SET content_md=?, edited_at=datetime('now') WHERE id=? AND user_id=? AND status='done' RETURNING *`)
      .bind(md, Number(sid), uid).first();
    if (row) return row;
    await first(env.DB.prepare(`SELECT 1 FROM summaries WHERE id=? AND user_id=?`).bind(Number(sid), uid), "summary not found");
    throw new HttpError(409, "summary is not finished yet");
  }],

  ["POST", /^\/api\/recordings\/(\d+)\/share$/, async (req, env, [rid], _u, _c, uid) => {
    const body = await readJSON<{ transcript?: unknown }>(req);
    if (body.transcript !== undefined && typeof body.transcript !== "boolean") throw new HttpError(400, "transcript must be a boolean");
    return first(env.DB.prepare(`UPDATE recordings SET share_token=coalesce(share_token, ?), share_transcript=coalesce(?, share_transcript)
      WHERE id=? AND user_id=? AND deleted_at IS NULL RETURNING share_token, share_transcript`)
      .bind(token(), body.transcript === undefined ? null : body.transcript ? 1 : 0, Number(rid), uid), "recording not found");
  }],

  ["DELETE", /^\/api\/recordings\/(\d+)\/share$/, async (_req, env, [rid], _u, _c, uid) => {
    const r = await env.DB.prepare(`UPDATE recordings SET share_token=NULL, share_transcript=0 WHERE id=? AND user_id=?`).bind(Number(rid), uid).run();
    if (!r.meta.changes) throw new HttpError(404, "recording not found");
    return { ok: true };
  }],
];

export const SHARE_PATH = /^\/s\/([A-Za-z0-9_-]{16,64})$/;

/** GET /s/<token>: a standalone page (no scripts), or 404. */
export async function sharePage(env: Env, tok: string): Promise<Response> {
  const rec = await env.DB.prepare(`SELECT id, title, created_at, duration_s, share_transcript FROM recordings
    WHERE share_token=? AND deleted_at IS NULL`).bind(tok).first<{ id: number; title: string; created_at: string; duration_s: number | null; share_transcript: number }>();
  if (!rec) return page("找不到這個分享", `<p class="muted">這個連結已失效，或錄音已被刪除。</p>`, 404);
  const sum = await env.DB.prepare(`SELECT content_md FROM summaries WHERE recording_id=? AND status='done' ORDER BY id DESC LIMIT 1`)
    .bind(rec.id).first<{ content_md: string }>();
  let body = `<p class="muted">${esc(rec.created_at.slice(0, 16))} UTC${rec.duration_s ? ` · ${clock(rec.duration_s * 1000)}` : ""}</p>`;
  body += sum?.content_md ? `<section>${markdown(sum.content_md)}</section>` : `<p class="muted">還沒有摘要。</p>`;
  if (rec.share_transcript) {
    const { results } = await env.DB.prepare(`SELECT s.start_ms, coalesce(sp.display_name, '講者') AS name, coalesce(s.text_clean, s.text_raw) AS text
      FROM segments s LEFT JOIN speakers sp ON sp.id=s.speaker_id WHERE s.recording_id=? ORDER BY s.start_ms, s.id`).bind(rec.id)
      .all<{ start_ms: number; name: string; text: string }>();
    if (results.length) body += `<h2>逐字稿</h2>` + results.map((s) =>
      `<p class="seg"><b>${esc(s.name)}</b> <span class="muted">${clock(s.start_ms)}</span><br>${esc(s.text)}</p>`).join("");
  }
  return page(rec.title, body, 200);
}

const esc = (s: string) => s.replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[c]!);
const pad = (n: number) => String(n).padStart(2, "0");
const clock = (ms: number) => {
  const s = Math.floor(ms / 1000);
  return s >= 3600 ? `${Math.floor(s / 3600)}:${pad(Math.floor(s / 60) % 60)}:${pad(s % 60)}` : `${Math.floor(s / 60)}:${pad(s % 60)}`;
};

/** The summaries' Markdown subset: headings, bullet / numbered lists, **bold**, paragraphs; citations [[id@mm:ss]] dropped. Escapes first. */
export function markdown(md: string): string {
  const inline = (s: string) => esc(s.replace(/\[\[[^\]]*\]\]/g, "").trimEnd()).replace(/\*\*(.+?)\*\*/g, "<b>$1</b>");
  const out: string[] = [];
  let list: "ul" | "ol" | null = null;
  const close = () => { if (list) out.push(`</${list}>`), (list = null); };
  for (const line of md.split("\n")) {
    const h = /^(#{1,4})\s+(.*)$/.exec(line);
    const li = /^\s*(?:[-*]|(\d+)\.)\s+(.*)$/.exec(line);
    if (h) { close(); const n = Math.min(h[1].length + 1, 4); out.push(`<h${n}>${inline(h[2])}</h${n}>`); }
    else if (li) {
      const kind = li[1] ? "ol" : "ul";
      if (list !== kind) { close(); out.push(`<${kind}>`); list = kind; }
      out.push(`<li>${inline(li[2])}</li>`);
    } else if (line.trim()) { close(); out.push(`<p>${inline(line)}</p>`); }
    else close();
  }
  close();
  return out.join("\n");
}

function page(title: string, body: string, status: number): Response {
  const html = `<!DOCTYPE html><html lang="zh-Hant"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<meta name="robots" content="noindex,nofollow"><title>${esc(title)} · 言錄</title><style>
body{margin:0;background:#F4F2EE;color:#1F1E1D;font:16px/1.7 -apple-system,BlinkMacSystemFont,"PingFang TC","Noto Sans TC",sans-serif}
main{max-width:760px;margin:40px auto;padding:40px 48px;background:#fff;border:1px solid #E6E3DE;border-radius:16px}
h1{font-size:28px;line-height:1.3;margin:0 0 4px}h2{font-size:20px;margin:28px 0 8px}h3,h4{font-size:17px;margin:20px 0 6px}
.muted{color:#86827C;font-size:14px}.seg{margin:0 0 14px}footer{text-align:center;color:#86827C;font-size:13px;margin:0 0 40px}
@media(max-width:640px){main{margin:0;border-radius:0;padding:28px 20px}}</style></head>
<body><main><h1>${esc(title)}</h1>${body}</main><footer>用言錄記錄 · 唯讀分享</footer></body></html>`;
  return new Response(html, { status, headers: {
    "content-type": "text/html; charset=utf-8", "cache-control": "no-store", "referrer-policy": "no-referrer",
    "x-robots-tag": "noindex", "content-security-policy": "default-src 'none'; style-src 'unsafe-inline'; frame-ancestors 'none'",
  } });
}
