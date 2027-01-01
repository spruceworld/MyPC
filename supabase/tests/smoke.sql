-- End-to-end smoke test of the schema: pair a PC, send commands, deliver, complete,
-- and check that one user can never see or drive another user's devices.
\set ON_ERROR_STOP on
set client_min_messages = warning;

insert into auth.users (id, email) values
  ('00000000-0000-0000-0000-00000000000a', 'alice@example.com'),
  ('00000000-0000-0000-0000-00000000000b', 'bob@example.com');

-- Alice asks for a pairing code.
set role authenticated;
select set_config('request.jwt.claim.sub', '00000000-0000-0000-0000-00000000000a', false);
select code from public.create_pairing_code('Gaming PC') \gset
select :'code' ~ '^[A-HJKMNP-Z2-9]{8}$' as code_format_ok \gset
\if :code_format_ok \else \echo 'FAIL code format' \quit \endif

-- The PC redeems it (as anon), typed with a dash and lower case.
reset role; set role anon;
select set_config('request.jwt.claim.sub', '', false);
select device_id, token from public.agent_pair(lower(left(:'code',4) || '-' || right(:'code',4)),
  '{"platform":"windows","hostname":"DESKTOP-1","agent_version":"0.1.0"}') \gset
select length(:'token') = 64 as paired \gset
\if :paired \else \echo 'FAIL pair' \quit \endif

select set_config('smoke.code', :'code', false), set_config('smoke.device_id', :'device_id', false);
-- Reusing the code fails.
do $$ begin
  perform public.agent_pair(current_setting('smoke.code'));
  raise exception 'FAIL: code reused';
exception when sqlstate '22023' then null; end $$;

-- Anonymous callers see no rows and cannot read token hashes at all.
select count(*) = 0 as anon_blind from public.devices \gset
\if :anon_blind \else \echo 'FAIL anon sees devices' \quit \endif
do $$ begin
  perform 1 from public.device_tokens;
  raise exception 'FAIL: anon read tokens';
exception when insufficient_privilege then null; end $$;

-- Alice sees her device and queues a command; the trigger nudges the device topic.
reset role; set role authenticated;
select set_config('request.jwt.claim.sub', '00000000-0000-0000-0000-00000000000a', false);
select count(*) = 1 as alice_sees from public.devices \gset
\if :alice_sees \else \echo 'FAIL alice sees device' \quit \endif
insert into public.commands (device_id, type, params)
  values (:'device_id', 'volume', '{"action":"set","level":40}');

-- Alice cannot forge a result or rename columns she should not touch.
do $$ begin
  update public.commands set status = 'succeeded';
  raise exception 'FAIL: user updated command';
exception when insufficient_privilege then null; end $$;
do $$ begin
  update public.devices set topic = 'x';
  raise exception 'FAIL: user changed topic';
exception when insufficient_privilege then null; end $$;
update public.devices set name = 'Desk PC';

-- Bob sees nothing and cannot queue commands for Alice's PC.
select set_config('request.jwt.claim.sub', '00000000-0000-0000-0000-00000000000b', false);
select count(*) = 0 as bob_blind from public.devices \gset
\if :bob_blind \else \echo 'FAIL bob sees device' \quit \endif
do $$ begin
  insert into public.commands (device_id, type) values (current_setting('smoke.device_id')::uuid, 'shutdown');
  raise exception 'FAIL: bob queued command';
exception when insufficient_privilege then null; end $$;

-- The agent fetches (exactly once), then completes.
reset role; set role anon;
select set_config('request.jwt.claim.sub', '', false);
select id as cmd_id from public.agent_pending(:'token') \gset
select :'cmd_id' <> '' as got_one \gset
\if :got_one \else \echo 'FAIL pending' \quit \endif
select count(*) = 0 as none_again from public.agent_pending(:'token') \gset
\if :none_again \else \echo 'FAIL pending twice' \quit \endif
\if :none_again \else \echo 'FAIL pending twice' \quit \endif
select public.agent_complete(:'token', :'cmd_id', true, '{"level":40}');
select * from public.agent_heartbeat(:'token', 'online', '{"info":{"battery":88}}');

-- Bad tokens are rejected with the "removed" code the agent looks for.
do $$ begin
  perform public.agent_pending('nope');
  raise exception 'FAIL: bad token accepted';
exception when sqlstate '28P01' then null; end $$;

reset role;
-- The nudge carries the command, signed with the device's token hash.
select bool_and(
         payload->>'sig' = encode(extensions.hmac(
           (payload->>'id') || '|' || (payload->>'type') || '|' || (payload->>'params') || '|' || (payload->>'ts'),
           encode(extensions.digest(:'token', 'sha256'), 'hex'), 'sha256'), 'hex')
         and payload->>'type' = 'volume'
         and (payload->>'params')::jsonb->>'level' = '40') as sig_ok
  from realtime.sent where event = 'nudge' \gset
\if :sig_ok \else \echo 'FAIL nudge signature' \quit \endif

select case when (select status from public.commands limit 1) = 'succeeded'
             and (select name from public.devices) = 'Desk PC'
             and (select (info->>'battery')::int from public.devices) = 88
             and (select count(*) from realtime.sent where event = 'nudge') = 1
            then 'SMOKE TEST PASSED' else 'FAIL final state' end as result;
