-- Full recomputation from the journal only. No access to maintenance tables.
BEGIN;
SET LOCAL search_path=ps,pg_catalog;
CREATE FUNCTION full_at(_t bigint,_e bigint)
RETURNS TABLE(p integer,g int[],b int,n bigint,nn bigint,total numeric,mn bigint,nd bigint)
LANGUAGE plpgsql STABLE SET search_path=pg_catalog,ps AS $$
#variable_conflict use_column
BEGIN
 IF NOT EXISTS(SELECT FROM batch WHERE t=_t AND e=_e AND engine='v1')
 THEN RAISE EXCEPTION 'unknown cut' USING ERRCODE='22023'; END IF;
 RETURN QUERY WITH
 cfg AS (SELECT mode,banded FROM batch WHERE t=_t AND e=_e),
 last_f AS (
  SELECT DISTINCT ON (a.id) a.* FROM batch j CROSS JOIN LATERAL unnest(j.ff) a
   WHERE j.t=_t AND j.e<=_e ORDER BY a.id,j.e DESC
 ), last_d AS (
  SELECT DISTINCT ON (a.ref) a.* FROM batch j CROSS JOIN LATERAL unnest(j.dd) a
   WHERE j.t=_t AND j.e<=_e ORDER BY a.ref,j.e DESC
 ), enriched AS (
  SELECT f.*,m.label,count(f.x) OVER w AS cnt,sum(f.x) OVER w AS sx
  FROM last_f f LEFT JOIN last_d m ON m.ref=f.ref AND NOT m.del WHERE NOT f.del
  WINDOW w AS (PARTITION BY f.p)
 ), classified AS (
  SELECT a.p,array_remove(ARRAY[CASE cfg.mode WHEN 'map' THEN a.label WHEN 'ref' THEN a.ref END],NULL) AS g,
   CASE WHEN NOT cfg.banded THEN 0 WHEN a.x IS NULL THEN -1
        ELSE (a.x::numeric*a.cnt>=a.sx)::int END AS b,a.x
  FROM enriched a CROSS JOIN cfg
 )
 SELECT p,g,b,count(*),count(x),sum(x),min(x),count(DISTINCT x) FROM classified GROUP BY p,g,b;
END $$;
CREATE FUNCTION assert_head(_t bigint) RETURNS void LANGUAGE plpgsql STABLE SET search_path=pg_catalog,ps AS $$
DECLARE z bigint;
BEGIN
 SELECT e INTO STRICT z FROM head WHERE t=_t;
 IF EXISTS(
  WITH truth AS MATERIALIZED (SELECT * FROM full_at(_t,z)),
  actual AS (SELECT p,g,b,n,nn,total,mn,nd FROM result WHERE t=_t),
  wanted AS (SELECT p,count(*) ng,sum(total) total FROM truth WHERE total>=10 GROUP BY p),
  got AS (SELECT p,ng,total FROM rollup WHERE t=_t)
  SELECT FROM ((TABLE truth EXCEPT ALL TABLE actual) UNION ALL (TABLE actual EXCEPT ALL TABLE truth)) a
  UNION ALL
  SELECT FROM ((TABLE wanted EXCEPT ALL TABLE got) UNION ALL (TABLE got EXCEPT ALL TABLE wanted)) b
 ) THEN RAISE EXCEPTION 'oracle mismatch tenant %, cut %',_t,z; END IF;
END $$;
COMMIT;
