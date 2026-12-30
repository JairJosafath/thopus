# Test environments

A test environment lends an agent what its sandbox lacks, such as a browser, a database or a GPU, for as long as the run
lasts.

![How an agent borrows a browser. The issue has the label env/browser. The implementer works in its sandbox and sends its files to a test environment with Playwright, where the tests run. The results come back, and the environment is deleted when the run ends.](../drawings/on-loan.svg)

The browser and the AWS environments are [tested against fakes](../reference/status.md).

## Use the browser

The browser comes with the chart. Make the label `env/browser` in the repository (*Issues*, *Labels*,
*New Label*), and put it on an issue before `status/ready`. Its implementer and verifier can then
run, by themselves:

```sh
thopus-env run browser -- npx playwright test
```

At most 2 runs at once, 180 minutes each. The reviewer gets none.

## Add an environment of your own

Whoever runs the cluster adds it [with a file](../advanced/test-environments.md): there is no form in the UI yet.

| The tests need | Use | It costs |
| --- | --- | --- |
| Chromium, Firefox, WebKit or a screen | The browser, which is there | Nothing extra |
| A database, or tools of your own | [An image of yours](../advanced/test-environments.md#an-environment-of-your-own) | Nothing extra |
| A GPU | [A machine on AWS](../advanced/test-environments.md#lease-a-gpu-machine-on-aws) | By the minute |
| macOS | [A Mac on AWS](../advanced/test-environments.md#lease-a-mac-on-aws) | 24 hours at least, about 16 dollars |
| Real phones | [AWS Device Farm](../advanced/test-environments.md#run-an-apps-tests-on-real-phones) | By the minute |

Those that cost have a budget a day of their own. Past it, no machine starts that day.

## Ask for it on an issue

An issue with the label `env/postgres` gets the environment `postgres`. Make the label in the repository first, and put it on
before `status/ready`. A label must be met: without the environment, the issue waits. What a quality standard or a tech
stack asks for by itself is skipped when it is missing.

The environment has a page in the UI, with who uses it now.

## When it doesn't work

| Reason | What to do |
| --- | --- |
| `WaitingForEnvironment`, on the work | Its message says whether the environment is missing, in use or over budget |
| `ImageNotPinned`, `CredentialsInvalid`, on the environment | [Repair its file or its key](../advanced/test-environments.md#when-it-doesnt-work) |

## Next steps

- [Write a good issue](write-issues.md): say what the browser must show.
- [Crews](../concepts/crews.md): a verifier tries each change before it merges.
