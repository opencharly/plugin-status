# plugin-status

The command `charly status`: which deployments there are, and in what state each one is.

```console
$ charly status
NAME       KIND    STATE    REVISION      MESSAGE
photos     volume  running  -             
shop       pod     running  1f0c6a9b2d47  up 3 minutes
shop.db    pod     stopped  1f0c6a9b2d47  
```

## Ask for the state

- `charly status` shows every deployment that the project you are in writes, and every one that this machine's local
  document writes. Outside a project, it shows those of the machine alone.
- `charly status shop shop.db` shows these two. A deployment written inside another is named by both, with a dot.
- `charly status --format json` prints a list with an entry for each: its `name`, its `kind` if core knows it, and under
  `status` the whole answer of its driver, or under `error` why there is none.

- An instance, a deployment that is `from:` another one, also has a copy of each deployment written inside that one. The
  documents do not write these copies, so the list leaves them out. Name one to see it: `charly status shop-2.db`.

## Read the answer

| Column | What it says |
|---|---|
| `STATE` | `running`, `stopped`, `absent` (a document writes it, and nothing of it is on the machine), `failed` or `paused` |
| `REVISION` | the start of the digest of what it was last brought to life from; `(admitted …)` is a newer one that is checked and not in use yet |
| `MESSAGE` | what the driver adds, its first line; `--format json` has all of it |

A deployment that gives no answer is shown with `-`. The reason is on stderr, the others are shown all the same, and
the exit status is 1. A deployment that is stopped or failed has given its answer: the exit status is 0.
