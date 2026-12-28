# Evidence

What shows that a change works, and where it goes. The rule is in [AGENTS.md](../../AGENTS.md): show, don't claim.

| What you have | Where it goes |
| --- | --- |
| Text: the output of a test, a check or a command | in the pull request; what a plan names, as a `.txt` or `.md` file in `docs/screenshots/` |
| A picture that shows your change | in the pull request, [by its commit](#a-picture-in-a-pull-request) |
| A picture that a workflow takes | in the run's artifact, as *Quickstart* does |
| A picture that a page of the docs shows | in `docs/images/`, taken by [a script](writing.md#facts) or [drawn](drawings.md) |

`docs/screenshots/` takes no new pictures. They had grown to 171 MB, most of every clone, and `make names`, a part
of `make check`, fails on a new one ([#880](https://github.com/JairJosafath/thopus/issues/880)).

## A picture in a pull request

On GitHub's page a person drags the picture into the text. An agent can't: the API takes no pictures. It uses two
commits on its own branch:

1. Commit the picture, in a folder `pictures/`, and keep the commit's hash.

   ```sh
   git add pictures/after.webp && git commit -m "The pictures of the pull request"
   git rev-parse HEAD
   ```

2. Take it out again in the next commit, and push both.

   ```sh
   git rm pictures/after.webp && git commit -m "The pictures are in the pull request"
   git push
   ```

3. Name it in the pull request by the hash.

   ```md
   ![The page after the change](https://raw.githubusercontent.com/JairJosafath/thopus/<hash>/pictures/after.webp)
   ```

GitHub keeps the commits of a pull request after the branch is gone, so the link stays. A clone doesn't fetch them,
if the pull request is **squashed** when it is merged. A merge commit would bring the picture into main's history.

- **Never link to a branch.** GitHub deletes it at the merge, and the link breaks.
- **Look before you push.** The picture is public for good: no names, tokens or addresses that aren't yours to show.
- **An artifact is no place for a picture that must last.** GitHub deletes it after some time, and only who is
  logged in can download it.

## An old picture

The pictures that nothing used any more were deleted on 2026-12-28, 783 of 795. Commit
`a7dccf8ef7085bb48115934abb4d82a2232f3fad` has them all:

```sh
git show a7dccf8ef7085bb48115934abb4d82a2232f3fad:docs/screenshots/docs-visual/home-light.webp > home-light.webp
```
