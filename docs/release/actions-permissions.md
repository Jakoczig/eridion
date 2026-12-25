# GitHub Actions: rights of the workflows

Audit and proposal of 24 December 2026. **No repository setting was changed and no workflow was changed for this.** The settings are the maintainer's decision. This is a self-review by the author of the workflows; the values were read from GitHub's API on that day.

## What the workflows need

| Workflow | Starts by | Needs from the repository | Has |
| --- | --- | --- | --- |
| `ci.yml` | Pull request, push to listed branches | Reading the source | `contents: read` |
| `go-desktop.yml` | Pull request, push to listed branches | Reading the source, including one pinned older commit | `contents: read` |
| `release-candidate.yml` | By hand, or a pull request that changes how releases are made | Nothing itself | `contents: read` |
| `release-build.yml` | Only called by the one above | Reading the source, including pinned older commits | `contents: read` |

Uploading and downloading files of the same run, and the caches, use separate credentials of the run. They need no further right.

**Good already**

- Every workflow states `permissions: contents: read` at the top, so every right that is not named is off. No job widens it.
- All actions are GitHub's own and are pinned to full revisions.
- No workflow uses a secret, `pull_request_target`, `workflow_run` or an environment. The repository has no Actions secret, variable, deploy key or webhook.
- Values from pull requests reach shell steps through environment variables or are full commit numbers.

## What is wider than necessary

| # | Finding | Effect |
| --- | --- | --- |
| A1 | The repository's default for the workflow token is **write** | None today. A new workflow, or one that loses its `permissions` line, could change code, releases and issues without anybody deciding it. |
| A2 | Actions **may create and approve pull requests** | None today. With A1, a workflow could approve its own change once `main` requires an approval. |
| A3 | **Any action** from anybody may be used, and pinning is not enforced | A later change could bring in a foreign action, or a tag that its owner can move. Only review stands against it. |
| A4 | `main` and the `v*` tags have **no rules** | A token or an account with write access can change them without a pull request or a green check. |
| A5 | Pull requests from outside need approval only from **first-time contributors** | After one accepted contribution, workflows start without a look. They only read, so this costs computing time rather than safety. |
| A6 | `go-desktop.yml` leaves its token in the checkout (`persist-credentials` is not off, unlike in the three others) | Later steps of the same job, which run code from npm and Go packages, can read a token that may only read a public repository and ends with the job. |
| A7 | Logs and files are kept for up to 90 days by default | The workflows ask for 14 days themselves. |

## Proposal

In this order, each step on its own. After each one, start a pull request's checks once; everything must still be green.

| Step | Where | Set | Covers | If something breaks |
| --- | --- | --- | --- | --- |
| 1 | *Settings › Actions › General › Workflow permissions* | "Read repository contents and packages permissions" | A1 | Nothing can break: every workflow already names its rights |
| 2 | The same place | Switch off "Allow GitHub Actions to create and approve pull requests" | A2 | No workflow does either |
| 3 | *Actions permissions* | "Allow Jakoczig, and select non-Jakoczig, actions": only *Actions created by GitHub*; and "Require actions to be pinned to a full-length commit SHA" | A3 | A refused action is named in the run |
| 4 | *Approval for running fork pull request workflows* | "Require approval for all external contributors" | A5 | — |
| 5 | *Rules › Rulesets* | The rules for `main` and `v*` from the [security review](security-review.md#recommended-repository-settings) | A4 | Rules can be set to *Evaluate* or off again |
| 6 | Pull request | The change below | A6 | The job fetches its pinned commit from the public repository without a token, as `release-build.yml` does |
| 7 | *Artifact and log retention* | 30 days | A7 | Older logs are gone; keep evidence that matters elsewhere |

Step 6, not applied:

```yaml
      - uses: actions/checkout@11d5960a326750d5838078e36cf38b85af677262 # v4
        with:
          ref: ${{ github.event.pull_request.head.sha || github.sha }}
          persist-credentials: false   # new
```

A test would keep it: every `actions/checkout` step has `persist-credentials: false`, every workflow has a top-level `permissions` with `contents: read` only, and no job adds to it. The second part is tested already, the third for the most dangerous rights (`tests/build/release-tools.test.cjs`).

**Do steps 1 and 2 before anything is merged into `main`.** Do step 5 before the integration is merged, or right after it.

## What stays as it is

- **No write right for releases.** Signing and publishing happen on the maintainer's own computers ([README](README.md#who-may-do-what)). A later workflow that needs a right gets it in its own job, for that right alone, and never in a job that runs code from packages.
- **No secrets in Actions.** Signing keys never belong there.
- `workflow_dispatch` of *Release candidate* can be started by anybody with write access. It checks that the commit is the tip of the chosen branch and produces unsigned files only.
