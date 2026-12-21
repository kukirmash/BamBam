BEGIN;
ALTER TABLE users ADD COLUMN deleted_at timestamptz;
ALTER TABLE tours ADD COLUMN guide_approval text NOT NULL DEFAULT '',
 ADD COLUMN driver_approval text NOT NULL DEFAULT '',
 ADD COLUMN published boolean NOT NULL DEFAULT false;
-- Действующие договоры сохраняются. Новые продажи требуют явного согласования.
ALTER TABLE tours ADD CONSTRAINT approved_publication CHECK (NOT published OR
  (status='Запланирована' AND guide_approval='accepted' AND (driver_id IS NULL OR driver_approval='accepted')));
ALTER TABLE notifications ADD COLUMN delivered_at timestamptz, ADD COLUMN read_at timestamptz, ADD COLUMN webhook_at timestamptz, ADD COLUMN retry_at timestamptz;
UPDATE notifications SET delivered_at=available_at,webhook_at=available_at WHERE available_at<=now();
CREATE INDEX notices_due ON notifications(available_at) WHERE delivered_at IS NULL;

INSERT INTO notifications(event_key,user_id,tour_id,message)
 SELECT gen_random_uuid()::text,x.staff,t.id,'Подтвердите участие в ранее назначенной экскурсии.'
 FROM tours t CROSS JOIN LATERAL (VALUES(t.guide_id),(t.driver_id)) AS x(staff)
 WHERE t.status='Запланирована' AND t.deleted_at IS NULL AND x.staff IS NOT NULL;

CREATE TABLE change_log (
 id bigserial PRIMARY KEY,
 occurred_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 actor text NOT NULL DEFAULT coalesce(nullif(current_setting('app.actor',true),''),'system'),
 kind text NOT NULL,
 object_id text NOT NULL,
 tour_id uuid,
 contract_number bigint,
 previous jsonb,
 current_state jsonb
);
CREATE INDEX log_contract ON change_log(contract_number,id DESC);
CREATE INDEX log_tour ON change_log(tour_id,id DESC);
CREATE INDEX log_object ON change_log(kind,object_id,id DESC);

-- Начальный снимок позволяет найти ранее назначенные ресурсы по UUID.
INSERT INTO change_log(actor,kind,object_id,tour_id,current_state)
 SELECT 'system:migration','assignment',t.id,t.id,to_jsonb(t) FROM tours t;

CREATE FUNCTION track_changes() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
 before_data jsonb:=to_jsonb(OLD);
 after_data jsonb:=to_jsonb(NEW);
 k text; a jsonb; b jsonb; trip uuid; num bigint;
BEGIN
 IF TG_TABLE_NAME='tours' THEN
   trip:=NEW.id;
   FOREACH k IN ARRAY ARRAY['assignment','tour'] LOOP
     IF k='assignment' THEN
       SELECT jsonb_object_agg(key,value) INTO a FROM jsonb_each(before_data)
        WHERE key IN ('guide_id','driver_id','bus_id','starts_at','ends_at','pickup_at','pickup_place','route_id','meeting_point_id','guide_approval','driver_approval','deleted_at','status');
       SELECT jsonb_object_agg(key,value) INTO b FROM jsonb_each(after_data)
        WHERE key IN ('guide_id','driver_id','bus_id','starts_at','ends_at','pickup_at','pickup_place','route_id','meeting_point_id','guide_approval','driver_approval','deleted_at','status');
     ELSE
       a:=before_data; b:=after_data;
     END IF;
     IF a IS DISTINCT FROM b THEN
       INSERT INTO change_log(kind,object_id,tour_id,previous,current_state) VALUES(k,trip,trip,a,b);
     END IF;
   END LOOP;
 ELSIF TG_TABLE_NAME='contracts' THEN
   FOREACH k IN ARRAY ARRAY['contract','ticket'] LOOP
     IF k='contract' THEN
       a:=OLD.document-'payments'-'ticket'; b:=NEW.document-'payments'-'ticket';
     ELSE
       a:=(OLD.document->'ticket')-'qrCode'; b:=(NEW.document->'ticket')-'qrCode';
     END IF;
     IF a IS DISTINCT FROM b THEN
       INSERT INTO change_log(kind,object_id,tour_id,contract_number,previous,current_state)
        VALUES(k,CASE WHEN k='ticket' THEN b->>'number' ELSE NEW.number::text END,NEW.tour_id,NEW.number,a,b);
     END IF;
   END LOOP;
 ELSIF TG_TABLE_NAME='bank_requests' AND before_data IS DISTINCT FROM after_data THEN
   INSERT INTO change_log(kind,object_id,tour_id,contract_number,previous,current_state)
    SELECT NEW.kind,NEW.request_id,tour_id,NEW.contract_number,before_data,after_data FROM contracts WHERE number=NEW.contract_number;
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER tours_log AFTER INSERT OR UPDATE ON tours FOR EACH ROW EXECUTE FUNCTION track_changes();
CREATE TRIGGER contracts_log AFTER INSERT OR UPDATE ON contracts FOR EACH ROW EXECUTE FUNCTION track_changes();
CREATE TRIGGER operations_log AFTER INSERT OR UPDATE ON bank_requests FOR EACH ROW EXECUTE FUNCTION track_changes();
COMMIT;
