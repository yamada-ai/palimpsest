-- Owner-only recovery of all live projections at a known journal head.
-- A repair does not create another logical revision. Evidence is not used
-- for recovery and is NOT repaired by this routine.
BEGIN;
SET LOCAL search_path=ps,pg_catalog;
CREATE FUNCTION rebuild_current(_t bigint,_expect bigint) RETURNS void
 LANGUAGE plpgsql VOLATILE SET search_path=pg_catalog,ps AS $$
DECLARE z bigint; conf batch%ROWTYPE;
BEGIN
 SELECT e INTO STRICT z FROM head WHERE t=_t FOR UPDATE;
 IF z IS DISTINCT FROM _expect THEN RAISE EXCEPTION 'stale recovery cut' USING ERRCODE='P0002'; END IF;
 SELECT * INTO STRICT conf FROM batch WHERE t=_t AND e=z AND engine='v1';
 IF (SELECT count(*) FROM batch WHERE t=_t AND e<=z)<>z
   OR EXISTS(SELECT FROM batch WHERE t=_t AND e>z) THEN RAISE EXCEPTION 'journal gap or trailing events'; END IF;
 DELETE FROM fact WHERE t=_t;
 DELETE FROM mapping WHERE t=_t;
 DELETE FROM moment WHERE t=_t;
 DELETE FROM member WHERE t=_t;
 DELETE FROM grp WHERE t=_t;
 DELETE FROM rollup WHERE t=_t;
 INSERT INTO fact SELECT _t,id,p,ref,x FROM (
   SELECT DISTINCT ON (a.id) a.* FROM batch j CROSS JOIN LATERAL unnest(j.ff) a
   WHERE j.t=_t AND j.e<=z ORDER BY a.id,j.e DESC
 ) f WHERE NOT del;
 INSERT INTO mapping SELECT _t,ref,label FROM (
   SELECT DISTINCT ON (a.ref) a.* FROM batch j CROSS JOIN LATERAL unnest(j.dd) a
   WHERE j.t=_t AND j.e<=z ORDER BY a.ref,j.e DESC
 ) m WHERE NOT del;
 INSERT INTO moment SELECT _t,p,count(x),sum(x) FROM fact WHERE t=_t AND x IS NOT NULL GROUP BY p;
 INSERT INTO member SELECT f.t,f.id,f.p,
   CASE WHEN conf.mode='ref' THEN ARRAY[f.ref] WHEN conf.mode='map' AND d.label IS NOT NULL
      THEN ARRAY[d.label] ELSE ARRAY[]::int[] END,
   CASE WHEN NOT conf.banded THEN 0 WHEN f.x IS NULL THEN -1
     WHEN f.x::numeric*m.n>=m.s THEN 1 ELSE 0 END,f.x
 FROM fact f LEFT JOIN mapping d USING(t,ref) LEFT JOIN moment m USING(t,p) WHERE f.t=_t;
 INSERT INTO grp SELECT _t,p,g,b,count(*),count(x),coalesce(sum(x),0),min(x),count(DISTINCT x)
 FROM member WHERE t=_t GROUP BY p,g,b;
 INSERT INTO rollup SELECT _t,p,count(*),sum(s) FROM grp WHERE t=_t AND nn>0 AND s>=10 GROUP BY p;
 PERFORM assert_head(_t);
END $$;
REVOKE ALL ON FUNCTION rebuild_current(bigint,bigint) FROM PUBLIC;
COMMIT;
