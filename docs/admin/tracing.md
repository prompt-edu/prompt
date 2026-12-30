---
title: Tracing
sidebar_position: 65
---

# Tracing (admin guide)

PROMPT can record how each request travels through its services and store these traces in a
[Jaeger](https://www.jaegertracing.io/) instance on the same host. Traces help to find slow
requests and the cause of errors. Tracing is off by default in production.

## Turn it on

Set the repository variable `TRACING_ENABLED=true` and deploy. The deployment then starts the
`jaeger` container (compose profile `tracing`) and points all servers at it.

With plain `docker compose`, set these in `.env`:

```bash
COMPOSE_PROFILES=tracing
OTEL_EXPORTER_OTLP_ENDPOINT=http://jaeger:4318
```

`COMPOSE_PROFILES` is a list. If you already use a profile, keep it: `COMPOSE_PROFILES=ai,tracing`.

To turn it off again, set `TRACING_ENABLED=false` and deploy. With plain `docker compose`, remove
`tracing` from `COMPOSE_PROFILES` and empty `OTEL_EXPORTER_OTLP_ENDPOINT` in `.env`, then recreate
the servers and stop Jaeger:

```bash
docker compose -f docker-compose.prod.yml up -d
docker compose -f docker-compose.prod.yml stop jaeger
```

The stored traces stay in the `jaeger_data` volume. Jaeger deletes expired traces only while it runs, so a stopped Jaeger keeps
them. To delete them, remove the stopped container and list the matching volumes:

```bash
docker compose -f docker-compose.prod.yml --env-file=.env.prod rm -f jaeger
docker volume ls --filter name=jaeger_data
```

The list can contain volumes of other Compose projects on the same host. Remove only the one of this
deployment, `<project>_jaeger_data`, where `<project>` is by default the name of the folder that
holds the Compose file:

```bash
docker volume rm <project>_jaeger_data
```

## Open Jaeger

Jaeger has no login. Its UI therefore listens on `127.0.0.1:16686` of the host only and is not
routed through Traefik. Reach it through an SSH tunnel:

```bash
ssh -L 16686:127.0.0.1:16686 <user>@<prompt-host>
```

Then open [http://127.0.0.1:16686](http://127.0.0.1:16686). Do not publish the port and do not add a Traefik route.

## Settings

| Variable | Default | Meaning |
| --- | --- | --- |
| `TRACING_ENABLED` | `false` | Starts Jaeger and turns tracing on in all servers. |
| `TRACE_RETENTION` | `168h` | How long a trace is kept. |
| `OTEL_TRACES_SAMPLER`, `OTEL_TRACES_SAMPLER_ARG` | `parentbased_traceidratio`, `0.1` | The deployment records 10 percent of the requests. Set `always_on` to record all. With plain `docker compose`, unset records every request. |

## Requests from outside

Traefik removes the `traceparent` and `tracestate` headers from incoming requests. Otherwise a
caller could force every one of its requests to be recorded and fill the disk.

This also cuts a trace where one server calls another through the public host. A phase server
calls core on the internal network (`SERVER_CORE_HOST`), so that call stays in the trace of the
request. Core calls a phase server through its public URL, for example when it copies or deletes
a course phase, and that call starts a trace of its own in the phase server. Find it through the
`trace_id` in the log line of the phase server.

If you put another proxy in front of the servers, remove the two headers there as well. Jaeger has
no size limit, so watch the free disk space of the host.

## Privacy

A trace contains the user ID, the user's roles, the course phase ID, the route, the caller's IP
address and the SQL text of each query. It does not contain names, e-mail addresses, query
strings or query arguments. Because user IDs are
personal data, keep `TRACE_RETENTION` short and limit SSH access to the host.

## Logs

The servers write JSON logs to stdout, one line per request with a `trace_id`. Search for that ID
in Jaeger to see the whole request. Jaeger has the trace only if the request was recorded: with
the default of 10 percent, most IDs from the logs have no trace. Set `OTEL_TRACES_SAMPLER=always_on`
while you look into a problem. Alerts belong on the logs, not on Jaeger.
