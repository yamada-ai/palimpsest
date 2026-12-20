-- Fragment used by compact.py inside the same transaction as the RFC01 journal.
-- Fixed plan: one partition p=0, mode=all, no dimension, nullable 35-bit x.
-- The three functions below are assembled from the unchanged validation/lock
-- and publication code plus this fragment. See generated/compact.sql.
 IF _mode <> 'all' OR cardinality(mops)>0 OR (cfg AND h>0)
    OR EXISTS(SELECT FROM unnest(fops) WHERE NOT del AND
     (p<>0 OR x<0 OR x>=34359738368)) THEN RAISE EXCEPTION 'outside compact plan'; END IF;
 IF h=0 THEN
   INSERT INTO shape VALUES(_t, _indexed);
 ELSIF (SELECT indexed FROM shape WHERE t=_t) IS DISTINCT FROM _indexed
 THEN RAISE EXCEPTION 'shape mismatch: rebuild required'; END IF;
 IF h>0 AND _indexed THEN
   SELECT coalesce(sum(n-nn),0), coalesce(sum(nd),0) INTO nz,dist FROM grp WHERE t=_t;
   SELECT coalesce(n,0),coalesce(s,0) INTO cnt,tot FROM moment WHERE t=_t AND p=0;
   cnt:=coalesce(cnt,0); tot:=coalesce(tot,0);
   -- Consolidate old and new leaf edits before checking zero crossings.
   FOR leaf IN WITH edits AS (
       SELECT f.x,-1 w FROM fact f JOIN unnest(fops) a ON a.id=f.id WHERE f.t=_t
       UNION ALL SELECT a.x,1 FROM unnest(fops) a WHERE NOT a.del)
       SELECT x,sum(w)::bigint dn FROM edits GROUP BY x HAVING sum(w)<>0
   LOOP
     IF leaf.x IS NULL THEN nz:=nz+leaf.dn; CONTINUE; END IF;
     cnt:=cnt+leaf.dn; tot:=tot+leaf.dn::numeric*leaf.x;
     SELECT n INTO oldcnt FROM node WHERE t=_t AND lv=0 AND ix=leaf.x;
     oldcnt:=coalesce(oldcnt,0);
     ddist:=((oldcnt+leaf.dn)>0)::int-(oldcnt>0)::int;
     dist:=dist+ddist;
     -- Only positive deltas can create a missing node. A negative edit
     -- must have a path from the old leaf. Delete empty nodes on that path.
     IF leaf.dn>0 THEN
       INSERT INTO node AS a(t,lv,ix,n,s,d)
         SELECT _t,j,leaf.x>>j,leaf.dn,leaf.dn::numeric*leaf.x,ddist
         FROM generate_series(0,CASE WHEN _band THEN 34 ELSE 0 END) j
       ON CONFLICT(t,lv,ix) DO UPDATE SET n=a.n+excluded.n,s=a.s+excluded.s,d=a.d+excluded.d;
     ELSE
       FOR jx IN 0..(CASE WHEN _band THEN 34 ELSE 0 END) LOOP
          UPDATE node SET n=n+leaf.dn,s=s+leaf.dn::numeric*leaf.x,d=d+ddist
           WHERE t=_t AND lv=jx AND ix=(leaf.x>>jx) RETURNING n INTO nleft;
          IF NOT FOUND THEN RAISE EXCEPTION 'missing old path'; END IF;
          IF nleft=0 THEN DELETE FROM node WHERE t=_t AND lv=jx AND ix=(leaf.x>>jx); END IF;
       END LOOP;
     END IF;
   END LOOP;
 END IF;
 -- inject original fact/mapping writes here
 @FACT@
 DELETE FROM rollup WHERE t=_t;
 DELETE FROM grp WHERE t=_t;
 DELETE FROM moment WHERE t=_t;
 IF h=0 OR NOT _indexed THEN
   INSERT INTO moment SELECT _t,0,count(x),sum(x) FROM fact WHERE t=_t HAVING count(x)>0;
   INSERT INTO grp
   SELECT _t,0,ARRAY[]::int[],band,count(*),count(x),coalesce(sum(x),0),min(x),count(distinct x)
   FROM (
     SELECT f.x,CASE WHEN NOT _band THEN 0 WHEN f.x IS NULL THEN -1
       WHEN f.x::numeric*m.n>=m.s THEN 1 ELSE 0 END band
     FROM fact f LEFT JOIN moment m USING(t,p) WHERE f.t=_t
   ) a GROUP BY band;
   IF _indexed THEN
     INSERT INTO node SELECT _t,0,x,count(*),sum(x),1 FROM fact
       WHERE t=_t AND x IS NOT NULL GROUP BY x;
     IF _band THEN
       FOR jx IN 1..34 LOOP
          INSERT INTO node SELECT _t,jx,ix>>1,sum(n),sum(s),sum(d) FROM node
            WHERE t=_t AND lv=jx-1 GROUP BY ix>>1;
       END LOOP;
     END IF;
   END IF;
 ELSE
   IF cnt>0 THEN INSERT INTO moment VALUES(_t,0,cnt,tot); END IF;
   IF _band THEN
     IF nz>0 THEN INSERT INTO grp VALUES(_t,0,'{}',-1,nz,0,0,NULL,0); END IF;
     IF cnt>0 THEN
       q:=boundary(tot,cnt);
       -- Disjoint cover of [0,q). One sibling per set bit. Bind the key
       -- before LIMIT so the plan can issue point reads in a generic plan.
       SELECT coalesce(sum(u.n),0),coalesce(sum(u.s),0),coalesce(sum(u.d),0)
         INTO ln,ls,ld FROM generate_series(0,34) j
         CROSS JOIN LATERAL (SELECT n,s,d FROM node
           WHERE t=_t AND lv=j AND ix=(q>>j)-1 LIMIT 1) u
         WHERE ((q>>j)&1)=1;
       IF ln>0 THEN
          INSERT INTO grp VALUES(_t,0,'{}',0,ln,ln,ls,
            (SELECT ix FROM node WHERE t=_t AND lv=0 AND ix<q ORDER BY ix LIMIT 1),ld);
       END IF;
       IF cnt>ln THEN
          INSERT INTO grp VALUES(_t,0,'{}',1,cnt-ln,cnt-ln,tot-ls,
            (SELECT ix FROM node WHERE t=_t AND lv=0 AND ix>=q ORDER BY ix LIMIT 1),dist-ld);
       END IF;
     END IF;
   ELSIF cnt+nz>0 THEN
     INSERT INTO grp VALUES(_t,0,'{}',0,cnt+nz,cnt,tot,
        (SELECT ix FROM node WHERE t=_t AND lv=0 ORDER BY ix LIMIT 1),dist);
   END IF;
 END IF;
 INSERT INTO rollup SELECT _t,0,count(*),sum(s) FROM grp
   WHERE t=_t AND nn>0 AND s>=10 HAVING count(*)>0;
