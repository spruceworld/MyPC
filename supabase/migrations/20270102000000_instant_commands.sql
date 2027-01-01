-- Instant commands.
--
-- Before: insert -> empty nudge -> agent calls agent_pending() -> runs -> reports.
-- Now:    insert -> nudge carrying the command, HMAC-signed -> agent runs at once -> reports.
--
-- The signing key is the device's token hash. Only the agent (which holds the
-- token and can hash it) and the database know it; no client can read
-- device_tokens. A nudge that fails verification, or is stale, makes the agent
-- fall back to agent_pending(), so older agents keep working unchanged.

alter table public.commands drop constraint if exists commands_type_check;
alter table public.commands add constraint commands_type_check check (type in (
  'ping', 'shutdown', 'restart', 'cancel_shutdown', 'sleep', 'hibernate',
  'lock', 'sign_out', 'volume', 'media', 'open_app', 'open_url',
  'screenshot', 'message', 'wake_checks', 'keys', 'clipboard'));

create or replace function public.private_nudge_device() returns trigger
language plpgsql security definer set search_path = '' as $$
declare
  v_topic  text;
  v_key    text;
  v_params text := new.params::text;
  v_ts     bigint := (extract(epoch from new.created_at) * 1000)::bigint;
  v_msg    text;
begin
  select d.topic, t.token_hash into v_topic, v_key
    from public.devices d
    join public.device_tokens t on t.device_id = d.id
   where d.id = new.device_id;
  if v_topic is null then
    return new;
  end if;

  -- Signed string: id|type|params|ts. params travels as the exact text signed.
  v_msg := new.id::text || '|' || new.type || '|' || v_params || '|' || v_ts::text;

  perform realtime.send(
    jsonb_build_object(
      'v', 1,
      'id', new.id,
      'type', new.type,
      'params', v_params,
      'ts', v_ts,
      'sig', encode(extensions.hmac(v_msg, v_key, 'sha256'), 'hex')
    ),
    'nudge', v_topic, false);
  return new;
exception when others then
  -- Realtime hiccups must never block queuing; the agent also polls.
  return new;
end;
$$;
revoke all on function public.private_nudge_device() from public, anon, authenticated;
