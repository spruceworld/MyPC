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
