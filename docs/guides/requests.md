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
repository. Its token then also needs *Issues: read and write*. On the app's page, tab *Settings*, open *Requests of* the
part:

| Set | To |
| --- | --- |
| The mode | `Ask`: each request waits for you |
| Who may ask | The logins of people, or teams (the token then needs *Members: read*). One of the two must name someone |

Only those people reach the planner. Everybody else's issues stay what they are.

## From Linear or Jira

A label in your tracker sends an item to thopus: whoever may label it in Linear, or edit it in Jira, can send a request.
Take the label off, and it is taken back.

| Tracker | You make there |
| --- | --- |
| Linear | An account for thopus, an API key with read and write, and a label such as `factory` |
| Jira Cloud | An account that may browse, comment and move items, an API token **with scopes** `read:jira-work`, `write:jira-work` and `read:jira-user`, and a label. The token expires |

Connecting the tracker has no form in the UI yet: whoever runs the cluster [does it with a
file](../advanced/requests.md). From then on you answer in *Decisions*, like every other request.

## Turn it off

For GitHub, set the mode to `Off` on the app's page. For a tracker, [take the source out](../advanced/requests.md#turn-it-off).
What a round already took goes on, but its item isn't answered. Then revoke the key.

thopus ends each comment with a line `<!-- … -->`. Leave it: it finds its comments by it.

## When it doesn't work

*Health* and the app's page say why. The common reasons:

| Reason | What to do |
| --- | --- |
| `Unauthorized` | The key or token was refused. Make a new one |
| `TokenLacksIssues` | Give it the right to read and write issues |
| `CannotClose` | [Name your Jira workflow's states](../advanced/requests.md#if-your-jira-workflow-differs) |
