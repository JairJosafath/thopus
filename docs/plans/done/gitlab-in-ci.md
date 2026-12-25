# Plan: the GitLab sitting without a person

Part of [#369](https://github.com/JairJosafath/thopus/issues/369), with #748 and #751 of
[#361](https://github.com/JairJosafath/thopus/issues/361). GitLab is open source, so what a person would
check with an account on gitlab.com, a workflow checks on a GitLab of its own.

## Goal

`hack/manual.sh run gitlab` runs on GitHub's hosted runner against a real GitLab, with no account, no key
and no person. What GitLab does unlike the fake GitLab is fixed in the fake or the adapter, with a test.

## Decisions

- **One GitLab for each job,** Community Edition with a runner in Docker (`hack/gitlab-local.sh`), pinned by
  digest. The Go tests and the cluster run side by side, as one machine hasn't the memory for both.
- **Its address is `http://203.0.113.1:443`.** The agents' fence lets them out to port 443 of addresses that
  aren't private. RFC 5737 keeps this one for documentation, so it is nobody's, and the fence stays as
  shipped. It is HTTP because nothing in an agent's sandbox or a Unit's CI takes a certificate of ours.
- **A group setting refuses the agents' tokens.** Every tier of a self-managed GitLab has project access
  tokens, but a group can turn them off. gitlab.com's free tier may word its refusal differently: the
  fake's test (`TestRefusedProjectAccessToken685`) keeps that.
- **The stand-in Agent works the issue** (`GITLAB_AGENT`), and the sitting reads through the API what it
  would ask a person to look at. It never writes that somebody looked.
- **The operator opens the merge request.** The guide stopped here on the first real GitLab: an agent's
  project token, `write_repository` and `read_api`, opens none, and the scope that would, `api`, also lets an
  agent change issues, comments and pipelines. So the token stays as it is, and the operator's account opens
  the merge request on GitLab (`ports.OperatorOpensPullRequests`). It is then the author, so where GitLab
  refuses an author's approval, the review is a comment.
- **All of the checkout.** The templates can need a newer Go than the last release's images have, so the
  toolchain, agent, seed and operator images are built from it too.
- **Always GitHub's machine.** The runner gets Docker and starts privileged jobs, which no device may give.

## Done when

Both jobs pass on the pull request, and their evidence is in `docs/screenshots/manual/gitlab/`.
