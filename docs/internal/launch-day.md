# Launch day

This is the rollback and log note for the hosted API. It does not change Railway, and it does not deploy.

The public API is the Railway service `allagio` in the allagio project, environment production. The origin is `https://allagio.dev`. Pocket ID is the separate `pocket-id` service. The database is `postgres-6iva`. Rolling the API back does not roll the database back, and it does not touch Pocket ID.

`AUTO_MIGRATE` stays off. A rollback redeploys the previous image. It does not run a down migration.

## Roll back

1. Leave variables alone. Do not start a new deploy from a branch.
2. Open Railway, the allagio project, production, service `allagio`, Deployments.
3. Note the commit on the deployment that is Active now.
4. Open the previous successful deployment. Railway still has that image.
5. Redeploy that deployment from its menu. That is the rollback. Do not deploy a newer commit.
6. Wait until that deployment is Active.
7. `GET https://allagio.dev/health`. The JSON `commit` field is the rolled-back SHA. It is `RAILWAY_GIT_COMMIT_SHA` when Railway set it, otherwise the SHA baked into the image.

If the deploy you are leaving already applied a migration, the older binary can disagree with the schema. Stop and ask before you roll the binary back.

## Where the logs are

Railway keeps the service logs on the `allagio` deployment. Open that deployment and view its logs. The process writes the Gin access log to stdout, and Railway stores that stream with the deployment. A rolled-back deployment has its own log stream. Pocket ID logs are on the `pocket-id` service, not on `allagio`. This repo does not ship API logs to another vendor.

## Who to ask

Ask Victor. The operator contact on the legal pages is `motricalavictor@gmail.com`. The GitHub issues for this repository are [vickhunter/allagio](https://github.com/vickhunter/allagio/issues).

This note was written from the repository. Railway was not changed to produce it.
