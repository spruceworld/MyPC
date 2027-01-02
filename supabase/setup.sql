-- MyPC: complete database setup for a new Supabase project.
-- Paste all of this into the SQL Editor and click Run. Safe to run once on an empty project.
-- Generated from supabase/migrations/*.sql

-- ===== migrations/20270101000000_init.sql =====
-- MyPC: remote control for your own computers.
--
-- Trust model
--   * People sign in with Google (Supabase Auth) and only ever see their own rows (RLS).
--   * A PC agent is not a Supabase user. It holds a long random device token, which we
--     store only as a SHA-256 hash. Every agent call goes through a SECURITY DEFINER
--     function that resolves the token to a device.
--   * Commands are delivered over authenticated RPC (agent_pending). The realtime
--     broadcast sent on insert is only a "you have mail" nudge with no payload, so a
--     forged nudge can do nothing except trigger a harmless fetch.

create extension if not exists pgcrypto with schema extensions;

-- ---------------------------------------------------------------------------
-- Tables
-- ---------------------------------------------------------------------------

create table public.devices (
  id            uuid primary key default gen_random_uuid(),
  user_id       uuid not null default auth.uid() references auth.users (id) on delete cascade,
  name          text not null check (char_length(name) between 1 and 60),
  platform      text,
  hostname      text,
  agent_version text,
  -- online | sleeping | shutting_down | restarting | off
  state         text not null default 'online',
  info          jsonb not null default '{}'::jsonb,
  topic         text not null unique,
  last_seen_at  timestamptz,
  created_at    timestamptz not null default now()
);
create index devices_user_id_idx on public.devices (user_id);

-- Token hashes live apart from devices so no client-facing policy can ever expose them.
create table public.device_tokens (
  device_id  uuid primary key references public.devices (id) on delete cascade,
  token_hash text not null unique
);

create table public.pairing_codes (
  code        text primary key,
  user_id     uuid not null default auth.uid() references auth.users (id) on delete cascade,
  device_name text not null check (char_length(device_name) between 1 and 60),
  expires_at  timestamptz not null default now() + interval '15 minutes',
  created_at  timestamptz not null default now()
);
create index pairing_codes_user_id_idx on public.pairing_codes (user_id);

create table public.commands (
  id           uuid primary key default gen_random_uuid(),
  device_id    uuid not null references public.devices (id) on delete cascade,
  user_id      uuid not null default auth.uid() references auth.users (id) on delete cascade,
  type         text not null check (type in (
                 'ping', 'shutdown', 'restart', 'cancel_shutdown', 'sleep', 'hibernate',
                 'lock', 'sign_out', 'volume', 'media', 'open_app', 'open_url',
                 'screenshot', 'message', 'wake_checks')),
  params       jsonb not null default '{}'::jsonb check (pg_column_size(params) < 4096),
  -- pending -> delivered -> succeeded | failed ; pending -> expired
  status       text not null default 'pending'
                 check (status in ('pending', 'delivered', 'succeeded', 'failed', 'expired')),
  result       jsonb,
  error        text,
  created_at   timestamptz not null default now(),
  -- A queued "shut down" must not fire hours later when a sleeping PC wakes up.
  expires_at   timestamptz not null default now() + interval '15 minutes',
  delivered_at timestamptz,
  completed_at timestamptz
);
create index commands_device_pending_idx on public.commands (device_id, created_at) where status = 'pending';
create index commands_user_created_idx on public.commands (user_id, created_at desc);

-- ---------------------------------------------------------------------------
-- Row level security (what signed-in people can do directly)
-- ---------------------------------------------------------------------------

alter table public.devices       enable row level security;
alter table public.device_tokens enable row level security; -- no policies: server-only
alter table public.pairing_codes enable row level security;
alter table public.commands      enable row level security;

create policy "own devices: read"   on public.devices for select to authenticated using (user_id = (select auth.uid()));
create policy "own devices: rename" on public.devices for update to authenticated using (user_id = (select auth.uid())) with check (user_id = (select auth.uid()));
create policy "own devices: remove" on public.devices for delete to authenticated using (user_id = (select auth.uid()));

-- Only the name is editable from the browser.
revoke update on public.devices from anon, authenticated;
grant  update (name) on public.devices to authenticated;
revoke insert on public.devices from anon, authenticated;

create policy "own pairing codes: read"   on public.pairing_codes for select to authenticated using (user_id = (select auth.uid()));
create policy "own pairing codes: delete" on public.pairing_codes for delete to authenticated using (user_id = (select auth.uid()));
revoke insert, update on public.pairing_codes from anon, authenticated;

create policy "own commands: read" on public.commands for select to authenticated using (user_id = (select auth.uid()));
create policy "own commands: send" on public.commands for insert to authenticated
  with check (
    user_id = (select auth.uid())
    and exists (select 1 from public.devices d where d.id = device_id and d.user_id = (select auth.uid()))
  );
create policy "own commands: clear" on public.commands for delete to authenticated using (user_id = (select auth.uid()));
revoke update on public.commands from anon, authenticated;
-- The browser may only choose what to send, never the outcome.
revoke insert on public.commands from anon, authenticated;
grant  insert (device_id, type, params) on public.commands to authenticated;

revoke all on public.device_tokens from anon, authenticated;

-- ---------------------------------------------------------------------------
-- Live updates for the dashboard (RLS still applies to postgres_changes)
-- ---------------------------------------------------------------------------

alter publication supabase_realtime add table public.devices, public.commands;

-- Nudge the agent the moment a command is queued.
create or replace function public.private_nudge_device() returns trigger
language plpgsql security definer set search_path = '' as $$
declare
  v_topic text;
begin
  select topic into v_topic from public.devices where id = new.device_id;
  if v_topic is not null then
    perform realtime.send('{}'::jsonb, 'nudge', v_topic, false);
  end if;
  return new;
exception when others then
  -- Realtime hiccups must never block queuing; the agent also polls.
  return new;
end;
$$;
revoke all on function public.private_nudge_device() from public, anon, authenticated;

create trigger commands_nudge after insert on public.commands
  for each row execute function public.private_nudge_device();

-- ---------------------------------------------------------------------------
-- Functions called from the browser
-- ---------------------------------------------------------------------------

-- 8 characters from an alphabet without look-alikes (no 0/O, 1/I/L): ~40 bits.
create or replace function public.create_pairing_code(p_device_name text)
returns table (code text, expires_at timestamptz)
language plpgsql security definer set search_path = '' as $$
declare
  v_uid      uuid := auth.uid();
  v_alphabet text := 'ABCDEFGHJKMNPQRSTUVWXYZ23456789';
  v_code     text;
  v_bytes    bytea;
  i          int;
begin
  if v_uid is null then
    raise exception 'not signed in' using errcode = '28000';
  end if;
  if coalesce(btrim(p_device_name), '') = '' or char_length(btrim(p_device_name)) > 60 then
    raise exception 'device name must be 1-60 characters' using errcode = '22023';
  end if;
  if (select count(*) from public.devices d where d.user_id = v_uid) >= 20 then
    raise exception 'device limit reached (20)' using errcode = '54000';
  end if;

  delete from public.pairing_codes pc where pc.user_id = v_uid or pc.expires_at < now();

  loop
    v_bytes := extensions.gen_random_bytes(8);
    v_code := '';
    for i in 0..7 loop
      v_code := v_code || substr(v_alphabet, (get_byte(v_bytes, i) % char_length(v_alphabet)) + 1, 1);
    end loop;
    begin
      insert into public.pairing_codes (code, user_id, device_name)
        values (v_code, v_uid, btrim(p_device_name));
      exit;
    exception when unique_violation then
      -- astronomically unlikely; try again
    end;
  end loop;

  return query select pc.code, pc.expires_at from public.pairing_codes pc where pc.code = v_code;
end;
$$;
revoke all on function public.create_pairing_code(text) from public, anon;
grant execute on function public.create_pairing_code(text) to authenticated;

-- ---------------------------------------------------------------------------
-- Functions called by the PC agent (anon key + device token)
-- ---------------------------------------------------------------------------

create or replace function public.private_device_for_token(p_token text) returns uuid
language sql stable security definer set search_path = '' as $$
  select dt.device_id
  from public.device_tokens dt
  where dt.token_hash = encode(extensions.digest(coalesce(p_token, ''), 'sha256'), 'hex');
$$;
revoke all on function public.private_device_for_token(text) from public, anon, authenticated;

create or replace function public.private_require_device(p_token text) returns uuid
language plpgsql stable security definer set search_path = '' as $$
declare
  v_id uuid := public.private_device_for_token(p_token);
begin
  if v_id is null then
    -- The agent treats this code as "I was removed" and uninstalls itself.
    raise exception 'unknown device' using errcode = '28P01';
  end if;
  return v_id;
end;
$$;
revoke all on function public.private_require_device(text) from public, anon, authenticated;

create or replace function public.agent_pair(p_code text, p_info jsonb default '{}'::jsonb)
returns table (device_id uuid, device_name text, token text, topic text)
language plpgsql security definer set search_path = '' as $$
declare
  v_code   public.pairing_codes;
  v_token  text := encode(extensions.gen_random_bytes(32), 'hex');
  v_topic  text := 'device-' || encode(extensions.gen_random_bytes(16), 'hex');
  v_id     uuid;
begin
  delete from public.pairing_codes pc
    where pc.code = upper(replace(replace(btrim(coalesce(p_code, '')), '-', ''), ' ', ''))
      and pc.expires_at > now()
    returning * into v_code;

  if v_code.code is null then
    raise exception 'invalid or expired pairing code' using errcode = '22023';
  end if;

  insert into public.devices (user_id, name, platform, hostname, agent_version, topic, last_seen_at, info)
    values (
      v_code.user_id,
      v_code.device_name,
      left(p_info ->> 'platform', 40),
      left(p_info ->> 'hostname', 80),
      left(p_info ->> 'agent_version', 20),
      v_topic,
      now(),
      coalesce(p_info -> 'info', '{}'::jsonb)
    )
    returning id into v_id;

  insert into public.device_tokens (device_id, token_hash)
    values (v_id, encode(extensions.digest(v_token, 'sha256'), 'hex'));

  return query select v_id, v_code.device_name, v_token, v_topic;
end;
$$;
revoke all on function public.agent_pair(text, jsonb) from public;
grant execute on function public.agent_pair(text, jsonb) to anon, authenticated;

create or replace function public.agent_heartbeat(p_token text, p_state text default 'online', p_info jsonb default null)
returns table (device_id uuid, device_name text, topic text)
language plpgsql security definer set search_path = '' as $$
declare
  v_id uuid := public.private_require_device(p_token);
begin
  if p_state not in ('online', 'sleeping', 'shutting_down', 'restarting', 'off') then
    p_state := 'online';
  end if;
  if p_info is not null and pg_column_size(p_info) > 16384 then
    raise exception 'info too large' using errcode = '54000';
  end if;

  update public.devices d set
    state         = p_state,
    last_seen_at  = now(),
    info          = coalesce(p_info -> 'info', d.info),
    platform      = coalesce(left(p_info ->> 'platform', 40), d.platform),
    hostname      = coalesce(left(p_info ->> 'hostname', 80), d.hostname),
    agent_version = coalesce(left(p_info ->> 'agent_version', 20), d.agent_version)
  where d.id = v_id;

  return query select d.id, d.name, d.topic from public.devices d where d.id = v_id;
end;
$$;
revoke all on function public.agent_heartbeat(text, text, jsonb) from public;
grant execute on function public.agent_heartbeat(text, text, jsonb) to anon, authenticated;

-- Hands over every live queued command exactly once and marks stale ones expired.
create or replace function public.agent_pending(p_token text)
returns table (id uuid, type text, params jsonb, created_at timestamptz)
language plpgsql security definer set search_path = '' as $$
declare
  v_id uuid := public.private_require_device(p_token);
begin
  update public.commands c set status = 'expired', completed_at = now()
    where c.device_id = v_id and c.status = 'pending' and c.expires_at <= now();

  update public.devices d set last_seen_at = now() where d.id = v_id;

  return query
    with picked as (
      select c.id from public.commands c
      where c.device_id = v_id and c.status = 'pending' and c.expires_at > now()
      order by c.created_at
      limit 20
      for update skip locked
    )
    update public.commands c set status = 'delivered', delivered_at = now()
      from picked where c.id = picked.id
      returning c.id, c.type, c.params, c.created_at;
end;
$$;
revoke all on function public.agent_pending(text) from public;
grant execute on function public.agent_pending(text) to anon, authenticated;

create or replace function public.agent_complete(
  p_token text, p_command_id uuid, p_ok boolean, p_result jsonb default null, p_error text default null)
returns void
language plpgsql security definer set search_path = '' as $$
declare
  v_id uuid := public.private_require_device(p_token);
begin
  if p_result is not null and pg_column_size(p_result) > 16384 then
    p_result := jsonb_build_object('truncated', true);
  end if;
  update public.commands c set
    status       = case when p_ok then 'succeeded' else 'failed' end,
    result       = p_result,
    error        = left(p_error, 500),
    completed_at = now()
  where c.id = p_command_id and c.device_id = v_id and c.status in ('delivered', 'pending');
end;
$$;
revoke all on function public.agent_complete(text, uuid, boolean, jsonb, text) from public;
grant execute on function public.agent_complete(text, uuid, boolean, jsonb, text) to anon, authenticated;

-- ---------------------------------------------------------------------------
-- Screenshots: private bucket, readable only by the device owner.
-- Files are written by the web app's /api/agent/screenshot route (service key)
-- at "<user_id>/<device_id>/<command_id>.jpg".
-- ---------------------------------------------------------------------------

insert into storage.buckets (id, name, public, file_size_limit, allowed_mime_types)
  values ('screenshots', 'screenshots', false, 5242880, array['image/jpeg'])
  on conflict (id) do nothing;

create policy "own screenshots: read" on storage.objects for select to authenticated
  using (bucket_id = 'screenshots' and (storage.foldername(name))[1] = (select auth.uid())::text);

-- Agent installer downloads (public). The CI workflow uploads mypc-agent.exe here.
insert into storage.buckets (id, name, public)
  values ('downloads', 'downloads', true)
  on conflict (id) do nothing;

-- ===== migrations/20270102000000_instant_commands.sql =====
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

-- ===== migrations/20270103000000_retention.sql =====
-- MyPC: delete command history older than 30 days, nightly (see the privacy
-- policy). Uses pg_cron, which Supabase provides; skipped where it's missing.
do $$
begin
  create extension if not exists pg_cron;
  perform cron.unschedule(jobid) from cron.job where jobname = 'mypc-prune-commands';
  perform cron.schedule(
    'mypc-prune-commands',
    '23 21 * * *', -- 02:53 India time
    $job$delete from public.commands where created_at < now() - interval '30 days'$job$
  );
exception when others then
  raise notice 'pg_cron not available (%); command history will not be pruned automatically', sqlerrm;
end
$$;
