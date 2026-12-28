---
name: charly-status
description: |-
  The command `charly status`: which deployments there are and in what state each is, for people and with `--format json` for programs. Use before asking an engine or a hypervisor directly what is running, or when a script has to know the state of a deployment.
---

# charly-status — the state of deployments

## When to load

Before you look up whether a deployment runs, and before you write anything that reads the state of one.

## Rules that never bend

1. **Ask charly, never the engine.** `charly status` shows every kind of deployment, whatever drives it. `podman ps` shows containers alone.
2. **A program reads `--format json`.** The table is for people: it cuts the revision and the message.
3. **The exit status says whether each deployment answered, not whether it runs.** A stopped one is exit status 0.
   Read its `state`.

## The procedure

1. `charly status` in a project shows the deployments of that project and those of this machine. Outside a project it
   shows those of the machine alone; `charly -C <directory> status` runs it in the project of that directory.
2. `charly status <deployment>...` shows the ones you name. One written inside another is `web.db`.
3. In a script, select what you need from the list:

   ```sh
   charly status --format json web | jq -r '.[0].status.state'
   ```

   The list has an entry for each name you give, also for one that no deployment has. An entry has `name`, `kind` if
   core knows it, and either `status` or `error`; with `error`, the line above prints `null`. In `status`, `state` is
   `running`, `stopped`, `absent`, `failed` or `paused`, and beside it are `revision`, `admitted` and `message`, where
   the driver gives them.

To wait until a deployment works, write a check with `retry` (`/charly-check:check`); do not repeat `charly status`.

## When it goes wrong

| Symptom | Cause | The ONE action |
|---|---|---|
| `no node is named "…"` | neither the project nor the local document has that name | run `charly status` without a name and take the deployment's name from there; for a name with a dot, check each part |
| a row with `-` as its state, and a reason on stderr | the driver of that deployment gave no answer | fix what the reason names; the other rows are right |
| `the project is not valid` | an error in the project's documents | fix the lines it names |
| a deployment is missing from the list | you are not in its project | `charly -C <directory> status` |
| a deployment inside an instance is missing | an instance (`from: <another deployment>`) has a copy of each deployment written inside its source, and no document writes the copy | name it: `charly status <instance>.<name>` |
