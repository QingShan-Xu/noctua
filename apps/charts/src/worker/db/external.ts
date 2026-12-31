import type { ExternalSource } from "../../shared/types";

export async function configured(db: D1Database) {
  const { results } = await db
    .prepare("SELECT * FROM external_sources ORDER BY id")
    .all<Record<string, string>>();
  return results.map((row) => ({
    ...row,
    enabled: !!Number(row.enabled),
    charts: JSON.parse(row.charts_json),
    field_map: JSON.parse(row.field_map_json),
    headers: JSON.parse(row.headers_json),
  }));
}

export async function register(db: D1Database, s: ExternalSource) {
  await db
    .prepare(
      `INSERT INTO external_sources
    (id,kind,name,description,target_source_id,channel,region,weight,enabled,base_url,feed_url,charts_json,field_map_json,headers_json,updated_at)
    VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
    ON CONFLICT(id) DO UPDATE SET
      kind=excluded.kind,name=excluded.name,description=excluded.description,target_source_id=excluded.target_source_id,
      channel=excluded.channel,region=excluded.region,weight=excluded.weight,enabled=excluded.enabled,
      base_url=excluded.base_url,feed_url=excluded.feed_url,charts_json=excluded.charts_json,
      field_map_json=excluded.field_map_json,headers_json=excluded.headers_json,updated_at=excluded.updated_at`,
    )
    .bind(
      s.id,
      s.kind,
      s.name,
      s.description ?? "",
      s.target_source_id ?? null,
      s.channel,
      s.region,
      s.weight,
      Number(s.enabled !== false),
      s.base_url ?? null,
      s.feed_url ?? null,
      JSON.stringify(s.charts),
      JSON.stringify(s.field_map ?? {}),
      JSON.stringify(s.headers ?? {}),
      new Date().toISOString(),
    )
    .run();
}
