# Requests from GitHub, Linear and Jira

A request is an item in your users' tracker that thopus turns into work, and answers on once it ships. It is off until
you turn it on.

![A request from a user goes there and back. It is an item in GitHub, Linear or Jira. You accept it, the planner makes issues from it, agents build them, and thopus releases them. Then the same item says which release has it.](../drawings/there-and-back.svg)

Requests are [Tested against fakes](../reference/status.md).

## How an item becomes work

| Stage | What happens | What the item says |
| --- | --- | --- |
| `Waiting` | It waits for you. You see its title and author, none of its text | |
| `Accepted`, `Planning` | The planner reads the title and up to 4,000 characters of the text, as data | |
| `Planned` | It is now issues | `Planned as "Add a dark theme", in release v0.3.0.` |
| `Released` | The work is out, and the item is closed | where it shipped |
| `Skipped`, `Declined` | The planner or you said no, and the item is closed | why |

The mode decides the first step. `Ask` waits for you, `On` sends each request straight
to the planner, and `Off` reads nothing. Use `On` only if every possible sender may
give your factory work. You need a planned app, here `webshop`.

## Answer a request

Open *Decisions* and filter on *Requests*. You see who asks and the title. Accept it, and the planner reads the rest;
decline it, and the item is closed with your no. The app's page has the same buttons.

## From GitHub issues

An app that [publishes its releases to GitHub](deploys.md#publish-to-github-or-gitlab) can take requests from the same
repository. Its token then also needs *Issues: read and write*. On the app's page, tab *Settings*, press *Change its
requests* under the part:

[`after v0.35.0`](../reference/status.md)

| Set | To |
| --- | --- |
| *Each request* | *Ask me first*: it waits for you |
| *People who may ask*, *Teams that may ask* | Names on GitHub. One of the two must name someone. For teams the token also needs *Members: read* |

Only those people reach the planner. Everybody else's issues stay what they are.

## From Linear or Jira

A label in your tracker sends an item to thopus: whoever may label it in Linear, or edit it in Jira, can send a request.
Take the label off, and it is taken back.

| Tracker | You make there |
| --- | --- |
| Linear | An account for thopus, an API key with read and write, and a label such as `factory` |
| Jira Cloud | An account that may browse, comment and move items, an API token **with scopes** `read:jira-work`, `write:jira-work` and `read:jira-user`, and a label. The token expires |

[`after v0.34.1`](../reference/status.md) Then open the app, *Settings*, *Requests from Linear and Jira*, and press *Connect Linear or Jira*. Give
the team or project, the label and the key. The form says what the key must be able to do, and links to where you make it. For Jira
it also asks for the *Cloud ID of the site*, with a link that shows it.

Within about a minute the page says whether the key works. At first each request waits for you in *Decisions*. *Change what
happens* sets that:

| Choose | Each request |
| --- | --- |
| *Ask me first* | waits for you |
| *Let each one through* | goes straight to the planner |
| *Read nothing* | stays where it is |

You need the right to [change the project's settings](../operate/access.md#who-can-do-what), and the right to act on its apps.

## Turn it off

For GitHub, choose *Read none* on the app's page. For Linear or Jira, press *Disconnect* there.
What a round already took goes on, but its item isn't answered. Then revoke the key.

thopus ends each comment with a line `<!-- … -->`. Leave it: it finds its comments by it.

## When it doesn't work

*Health* and the app's page say why. The common reasons:

| Reason | What to do |
| --- | --- |
| `Unauthorized` | The key or token was refused. Make a new one, and press *Replace the key* |
| `TokenLacksIssues` | Give it the right to read and write issues |
| `CannotClose` | Your Jira workflow has other states: whoever runs the cluster [names them](../advanced/requests.md#if-your-jira-workflow-differs) |
