// Action items (待辦) across meetings. Rows are written by the runner's summary result (runner.ts, saveActionItems).
import { type Handler, type Env, HttpError, first, readJSON } from "./http";

const MAX_ITEMS = 50;
const MAX_TEXT = 500;
const str = (v: unknown, max: number) => (typeof v === "string" && v.trim() ? v.trim().slice(0, max) : null);

/** Replaces the recording's open items with `raw` (a runner-supplied array; junk entries are skipped). Done items stay. */
export async function saveActionItems(env: Env, uid: number, rid: number, sid: number, raw: unknown[]) {
  const ins = env.DB.prepare(`INSERT INTO action_items(user_id, recording_id, summary_id, text, owner, due) VALUES(?, ?, ?, ?, ?, ?)`);
  const stmts = [env.DB.prepare(`DELETE FROM action_items WHERE recording_id=? AND user_id=? AND done_at IS NULL`).bind(rid, uid)];
  for (const it of raw.slice(0, MAX_ITEMS)) {
    const o = (it ?? {}) as Record<string, unknown>;
    const text = str(o.text, MAX_TEXT);
    if (!text) continue;
    const due = str(o.due, 10);
    stmts.push(ins.bind(uid, rid, sid, text, str(o.owner, 100), due && /^\d{4}-\d{2}-\d{2}$/.test(due) ? due : null));
  }
  await env.DB.batch(stmts);
}

export const actionRoutes: [string, RegExp, Handler][] = [
  // ?open=1 only the not-done ones; ?folder=<id> that folder and its subfolders. Newest first.
  ["GET", /^\/api\/action-items$/, async (_req, env, _p, url, _c, uid) => {
    const folder = url.searchParams.get("folder");
    if (folder !== null && !/^\d+$/.test(folder)) throw new HttpError(400, "folder must be an integer");
    const { results } = await env.DB.prepare(`SELECT a.id, a.recording_id, a.summary_id, a.text, a.owner, a.due, a.done_at, a.created_at,
        r.title AS recording_title, r.created_at AS recording_date, r.folder_id
      FROM action_items a JOIN recordings r ON r.id=a.recording_id AND r.user_id=a.user_id
      WHERE a.user_id=?1 AND r.deleted_at IS NULL AND (?2=0 OR a.done_at IS NULL)
        AND (?3 IS NULL OR r.folder_id IN (WITH RECURSIVE f(id) AS (SELECT ?3 UNION ALL SELECT c.id FROM folders c JOIN f ON c.parent_id=f.id AND c.user_id=?1) SELECT id FROM f))
      ORDER BY a.created_at DESC, a.id DESC LIMIT 500`)
      .bind(uid, ["1", "true"].includes(url.searchParams.get("open") ?? "") ? 1 : 0, folder === null ? null : Number(folder)).all();
    return results;
  }],

  ["PATCH", /^\/api\/action-items\/(\d+)$/, async (req, env, [aid], _u, _c, uid) => {
    const b = await readJSON<{ done?: unknown; text?: unknown }>(req);
    if (b.done !== undefined && typeof b.done !== "boolean") throw new HttpError(400, "done must be a boolean");
    const text = b.text === undefined ? undefined : str(b.text, MAX_TEXT);
    if (b.text !== undefined && !text) throw new HttpError(400, `text must be 1-${MAX_TEXT} characters`);
    if (b.done === undefined && text === undefined) throw new HttpError(400, "done or text required");
    return first(env.DB.prepare(`UPDATE action_items SET text=COALESCE(?3, text),
        done_at=CASE WHEN ?4 IS NULL THEN done_at WHEN ?4=1 THEN COALESCE(done_at, datetime('now')) ELSE NULL END
      WHERE id=?1 AND user_id=?2 RETURNING id, recording_id, text, owner, due, done_at, created_at`)
      .bind(Number(aid), uid, text ?? null, b.done === undefined ? null : b.done ? 1 : 0), "action item not found");
  }],
];
