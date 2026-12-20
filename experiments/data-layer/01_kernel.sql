-- PostgreSQL 16. Install once in an empty test database as its owner.
-- No extensions. One small fixed plan; each call is one atomic command.
BEGIN;
CREATE SCHEMA ps;
SET LOCAL search_path=ps,pg_catalog;
CREATE TYPE fact_edit AS (id bigint, p integer, ref integer, x bigint, del boolean);
CREATE TYPE map_edit AS (ref integer, label integer, del boolean);
CREATE TYPE key_mode AS ENUM ('map','ref','all');

-- Authoritative transaction journal. The full configuration here is just
-- (mode,banded). c is the last change of that pair; d is the last data command.
CREATE TABLE batch(
 t bigint, e bigint CHECK(e>0), req text NOT NULL, c bigint NOT NULL, d bigint NOT NULL,
 mode key_mode NOT NULL, banded boolean NOT NULL, engine text NOT NULL CHECK(engine='v1'),
 ff fact_edit[] NOT NULL, dd map_edit[] NOT NULL, PRIMARY KEY(t,e), UNIQUE(t,req),
 CHECK(0<c AND c<=e AND 0<=d AND d<=e));
CREATE TABLE head(t bigint PRIMARY KEY,e bigint NOT NULL DEFAULT 0 CHECK(e>=0));
-- Current projections. Physical identity survives corrections to every other field.
CREATE TABLE fact(t bigint, id bigint, p integer NOT NULL, ref integer NOT NULL, x bigint, PRIMARY KEY(t,id));
CREATE INDEX fact_lookup ON fact(t,ref,id);
CREATE INDEX fact_cross ON fact(t,p,x,id) WHERE x IS NOT NULL;
CREATE TABLE mapping(t bigint, ref integer, label integer NOT NULL, PRIMARY KEY(t,ref));
-- Only non-NULL inputs. No row means no defined mean.
CREATE TABLE moment(t bigint,p integer,n bigint NOT NULL CHECK(n>0),s numeric NOT NULL, PRIMARY KEY(t,p));
CREATE FUNCTION boundary(s numeric,n bigint) RETURNS bigint LANGUAGE sql IMMUTABLE STRICT
 AS $$ SELECT (div(s,n::numeric) + (mod(s,n::numeric)>0)::int)::bigint $$;
-- Group element g is [] for a missing key or a single unkeyed group,
-- [value] for an ordinary key. Never use a reserved business value.
CREATE TABLE member(t bigint,id bigint,p integer NOT NULL,g int[] NOT NULL,b int NOT NULL,x bigint,PRIMARY KEY(t,id));
CREATE INDEX member_key ON member(t,p,g,b,x);
CREATE TABLE grp(t bigint,p integer,g int[],b int,n bigint NOT NULL CHECK(n>0),
 nn bigint NOT NULL CHECK(nn BETWEEN 0 AND n),s numeric NOT NULL,
 mn bigint,nd bigint NOT NULL CHECK(nd BETWEEN 0 AND nn),
 PRIMARY KEY(t,p,g,b),CHECK((nn=0)=(mn IS NULL)),CHECK(nn>0 OR s=0));
CREATE VIEW result AS SELECT t,p,g,b,n,nn,CASE WHEN nn>0 THEN s END AS total,mn,nd FROM grp;
-- Downstream: regroup only groups with SUM(x)>=10.
CREATE TABLE rollup(t bigint,p integer,ng bigint NOT NULL CHECK(ng>0),total numeric NOT NULL,PRIMARY KEY(t,p));

-- Rebuildable evidence. Kept per cut for inspection, not required forever.
CREATE TABLE moment_step(t bigint,e bigint,p integer,lo_old bigint,n bigint NOT NULL CHECK(n>=0),
 s numeric NOT NULL,PRIMARY KEY(t,e,p), CHECK(n>0 OR s=0));
CREATE TABLE candidate(t bigint,e bigint,id bigint,reason int NOT NULL,PRIMARY KEY(t,e,id));
CREATE TABLE contribution(t bigint,e bigint,id bigint,sgn int CHECK(sgn IN (-1,1)),p integer NOT NULL,
 g int[] NOT NULL,b int NOT NULL,x bigint,PRIMARY KEY(t,e,id,sgn));
CREATE INDEX contribution_key ON contribution(t,e,p,g,b);
-- Both states are retained, including keys with no visible change. n=0 encodes absence.
CREATE TABLE step(t bigint,e bigint,p integer,g int[],b int,
 old_n bigint NOT NULL,old_nn bigint NOT NULL,old_s numeric NOT NULL,old_mn bigint,old_nd bigint NOT NULL,
 n bigint NOT NULL CHECK(n>=0),nn bigint NOT NULL CHECK(nn BETWEEN 0 AND n),s numeric NOT NULL,mn bigint,nd bigint NOT NULL,
 PRIMARY KEY(t,e,p,g,b),CHECK(nn>0 OR s=0));
CREATE VIEW changed AS SELECT * FROM step WHERE
 ROW(old_n,old_nn,old_s,old_mn,old_nd) IS DISTINCT FROM ROW(n,nn,s,mn,nd);
CREATE TABLE roll_step(t bigint,e bigint,p integer,ng bigint NOT NULL CHECK(ng>=0),
 total numeric NOT NULL,PRIMARY KEY(t,e,p),CHECK(ng>0 OR total=0));

CREATE FUNCTION apply_batch(_t bigint,_expect bigint,_req text,_mode key_mode,_band boolean,
 _facts jsonb DEFAULT '[]', _maps jsonb DEFAULT '[]') RETURNS bigint
 LANGUAGE plpgsql VOLATILE SET search_path=pg_catalog,ps AS $$
DECLARE
 prev batch%ROWTYPE; seen batch%ROWTYPE; h bigint; z bigint; cfg boolean;
 fops fact_edit[]; mops map_edit[];
BEGIN
 IF _t IS NULL OR _expect IS NULL OR _req IS NULL OR _req='' OR _mode IS NULL OR _band IS NULL
    OR jsonb_typeof(_facts) IS DISTINCT FROM 'array' OR jsonb_typeof(_maps) IS DISTINCT FROM 'array'
 THEN RAISE EXCEPTION 'invalid batch' USING ERRCODE='22023'; END IF;
 -- Input is a set of final operations. Duplicate keys are ambiguous and rejected.
 SELECT ARRAY(SELECT a FROM jsonb_populate_recordset(NULL::fact_edit,_facts) a ORDER BY id) INTO fops;
 SELECT ARRAY(SELECT a FROM jsonb_populate_recordset(NULL::map_edit,_maps) a ORDER BY ref) INTO mops;
 IF EXISTS (SELECT FROM unnest(fops) a WHERE id IS NULL OR del IS NULL
    OR (del AND (p IS NOT NULL OR ref IS NOT NULL OR x IS NOT NULL))
    OR (NOT del AND (p IS NULL OR ref IS NULL)))
 OR EXISTS (SELECT FROM unnest(mops) a WHERE ref IS NULL OR del IS NULL OR del<>(label IS NULL))
 OR EXISTS (SELECT FROM unnest(fops) GROUP BY id HAVING count(*)>1)
 OR EXISTS (SELECT FROM unnest(mops) GROUP BY ref HAVING count(*)>1)
 OR EXISTS (SELECT FROM jsonb_array_elements(_facts) a
    WHERE a IS DISTINCT FROM to_jsonb(jsonb_populate_record(NULL::fact_edit,a)))
 OR EXISTS (SELECT FROM jsonb_array_elements(_maps) a
    WHERE a IS DISTINCT FROM to_jsonb(jsonb_populate_record(NULL::map_edit,a)))
 THEN RAISE EXCEPTION 'malformed or duplicate edit' USING ERRCODE='22023'; END IF;

 INSERT INTO head(t) VALUES(_t) ON CONFLICT DO NOTHING;
 SELECT e INTO STRICT h FROM head WHERE t=_t FOR UPDATE;
 SELECT * INTO seen FROM batch WHERE t=_t AND req=_req;
 IF FOUND THEN
   IF ROW(seen.e-1,seen.mode,seen.banded,seen.ff,seen.dd)
      IS DISTINCT FROM ROW(_expect,_mode,_band,fops,mops)
   THEN RAISE EXCEPTION 'request reused with different payload' USING ERRCODE='22023'; END IF;
   RETURN seen.e;
 END IF;
 IF h<>_expect THEN RAISE EXCEPTION 'stale base %, head %',_expect,h USING ERRCODE='P0002'; END IF;
 IF h>0 THEN SELECT * INTO STRICT prev FROM batch WHERE t=_t AND e=h; END IF;
 z:=h+1;
 cfg:=h=0 OR ROW(prev.mode,prev.banded) IS DISTINCT FROM ROW(_mode,_band);
 INSERT INTO batch VALUES(_t,z,_req,CASE WHEN cfg THEN z ELSE prev.c END,
   CASE WHEN cardinality(fops)+cardinality(mops)>0 THEN z ELSE coalesce(prev.d,0) END,
   _mode,_band,'v1',fops,mops);

 -- Stage 1: fold signed fact deltas BEFORE changing the fact table.
 WITH parts AS (
   SELECT f.p,-1 AS w,f.x FROM unnest(fops) a JOIN fact f ON f.t=_t AND f.id=a.id WHERE f.x IS NOT NULL
   UNION ALL
   SELECT a.p,1,a.x FROM unnest(fops) a WHERE NOT a.del AND a.x IS NOT NULL
 ), dif AS (
   SELECT p,sum(w) dn,sum(w::numeric*x) ds FROM parts GROUP BY p
 )
 INSERT INTO moment_step
 SELECT _t,z,dif.p,boundary(m.s,m.n),coalesce(m.n,0)+dn,coalesce(m.s,0)+ds
 FROM dif LEFT JOIN moment m ON m.t=_t AND m.p=dif.p;
 DELETE FROM moment m USING moment_step v WHERE v.t=_t AND v.e=z AND m.t=_t AND m.p=v.p;
 INSERT INTO moment SELECT t,p,n,s FROM moment_step WHERE t=_t AND e=z AND n>0;
 DELETE FROM fact f USING unnest(fops) a WHERE f.t=_t AND f.id=a.id AND a.del;
 INSERT INTO fact SELECT _t,id,p,ref,x FROM unnest(fops) WHERE NOT del
 ON CONFLICT(t,id) DO UPDATE SET p=excluded.p,ref=excluded.ref,x=excluded.x;
 DELETE FROM mapping m USING unnest(mops) a WHERE m.t=_t AND m.ref=a.ref AND a.del;
 INSERT INTO mapping SELECT _t,ref,label FROM unnest(mops) WHERE NOT del
 ON CONFLICT(t,ref) DO UPDATE SET label=excluded.label;

 -- Stage 2: union of causes, including lookup misses and rows not edited.
 -- Changed ids cover removals and ref moves. For other ids old/new refs agree.
 INSERT INTO candidate
 SELECT _t,z,id,bit_or(why) FROM (
   SELECT id,1 AS why FROM unnest(fops)
   UNION ALL
   SELECT f.id,2 FROM unnest(mops) a JOIN fact f ON f.t=_t AND f.ref=a.ref WHERE _mode='map'
   UNION ALL
   SELECT f.id,4 FROM moment_step v JOIN moment m ON m.t=_t AND m.p=v.p
     JOIN fact f ON f.t=_t AND f.p=v.p AND f.x IS NOT NULL
       AND f.x>=least(v.lo_old,boundary(m.s,m.n)) AND f.x<greatest(v.lo_old,boundary(m.s,m.n))
   WHERE v.t=_t AND v.e=z AND v.lo_old IS NOT NULL AND _band
   UNION ALL
   SELECT f.id,8 FROM fact f WHERE cfg AND f.t=_t
 ) q GROUP BY id;
 -- Stage 3: snapshot the exact old contribution, then install the new one.
 INSERT INTO contribution
 SELECT _t,z,m.id,-1,m.p,m.g,m.b,m.x FROM candidate c JOIN member m USING(t,id) WHERE c.t=_t AND c.e=z;
 INSERT INTO contribution
 SELECT _t,z,f.id,1,f.p,
    CASE WHEN _mode='ref' THEN ARRAY[f.ref] WHEN _mode='map' AND d.label IS NOT NULL
         THEN ARRAY[d.label] ELSE ARRAY[]::int[] END,
    CASE WHEN NOT _band THEN 0 WHEN f.x IS NULL THEN -1
         WHEN f.x::numeric*m.n>=m.s THEN 1 ELSE 0 END,f.x
 FROM candidate c JOIN fact f USING(t,id) LEFT JOIN mapping d USING(t,ref)
 LEFT JOIN moment m USING(t,p) WHERE c.t=_t AND c.e=z;
 DELETE FROM member m USING candidate c WHERE c.t=_t AND c.e=z AND m.t=_t AND m.id=c.id;
 INSERT INTO member SELECT t,id,p,g,b,x FROM contribution WHERE t=_t AND e=z AND sgn=1;

 -- Stage 4: group-valued state by signed addition, MIN and COUNT DISTINCT
 -- by indexed group rebuild. Keys with cancelling deltas are intentional.
 WITH dif AS (
  SELECT p,g,b,sum(sgn) dn,coalesce(sum(sgn) FILTER(WHERE x IS NOT NULL),0) dnn,
   coalesce(sum(sgn::numeric*x),0) ds FROM contribution WHERE t=_t AND e=z GROUP BY p,g,b
 )
 INSERT INTO step
 SELECT _t,z,a.p,a.g,a.b,coalesce(o.n,0),coalesce(o.nn,0),coalesce(o.s,0),o.mn,coalesce(o.nd,0),
  coalesce(o.n,0)+a.dn,coalesce(o.nn,0)+a.dnn,coalesce(o.s,0)+a.ds,ext.mn,ext.nd
 FROM dif a LEFT JOIN grp o ON o.t=_t AND o.p=a.p AND o.g=a.g AND o.b=a.b
 CROSS JOIN LATERAL (
  SELECT min(x) mn,count(DISTINCT x) nd FROM member m
  WHERE m.t=_t AND m.p=a.p AND m.g=a.g AND m.b=a.b
 ) ext;
 DELETE FROM grp o USING changed v WHERE v.t=_t AND v.e=z AND o.t=_t
   AND (o.p,o.g,o.b)=(v.p,v.g,v.b);
 INSERT INTO grp SELECT t,p,g,b,n,nn,s,mn,nd FROM changed WHERE t=_t AND e=z AND n>0;

 -- Stage 5: negative old and positive new rows through a second predicate.
 WITH parts AS (
   SELECT p,-1 w,old_s AS amt FROM changed WHERE t=_t AND e=z AND old_nn>0 AND old_s>=10
   UNION ALL
   SELECT p,1,s FROM changed WHERE t=_t AND e=z AND nn>0 AND s>=10
 ), dif AS (
   SELECT p,sum(w) dn,sum(w*amt) ds FROM parts GROUP BY p
 )
 INSERT INTO roll_step SELECT _t,z,a.p,coalesce(r.ng,0)+dn,coalesce(r.total,0)+ds
 FROM dif a LEFT JOIN rollup r ON r.t=_t AND r.p=a.p WHERE dn<>0 OR ds<>0;
 DELETE FROM rollup r USING roll_step v WHERE v.t=_t AND v.e=z AND r.t=_t AND r.p=v.p;
 INSERT INTO rollup SELECT t,p,ng,total FROM roll_step WHERE t=_t AND e=z AND ng>0;
 UPDATE head SET e=z WHERE t=_t AND e=h;
 IF NOT FOUND THEN RAISE EXCEPTION 'head moved'; END IF;
 RETURN z;
END $$;
REVOKE ALL ON FUNCTION apply_batch(bigint,bigint,text,key_mode,boolean,jsonb,jsonb) FROM PUBLIC;
COMMIT;
