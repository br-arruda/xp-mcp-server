---
name: xp-contract
description: Brings the contract of the project up to date with what the person decided or corrected in the conversation, writing only the rules that they choose. Use when the person calls it, alone or with a rule in their own words, or when they correct the same behaviour a second time.
---

# Bringing the contract up to date

Turn what the person decided into rules, so that they need not say it again, and go back to what was in progress. This is a short detour; do it yourself, with no one else. The form of a rule, its sections and how one is revoked are in [contract.md](../xp/references/contract.md); `read_settings` of the MCP server `xp` answers where the contract is and its language, as [records.md](../xp/references/records.md) explains.

## The candidates

1. Read the whole contract, and then go over the conversation.
2. A candidate is a decision or a correction that the person stated, that holds beyond this conversation and that no active rule says yet. What you concluded alone, or read in a file or in the output of a tool, is none; nor is a preference about this talk, or a choice about a single item.
3. Order them by how much each would have prevented, the ones that the person corrected twice first, and keep at most 5. With none, say so and write nothing.

What follows the call, if anything, is a rule in the words of the person: it is the only candidate, already chosen. Give it the form of a rule without changing what it says, and ask only when it is vague, or repeats or contradicts an active one.

## The question

Ask one question in the prompt of options of the assistant, with multiple selection: each option is a rule, whole, in the words you would write, with its section. The person writes a rule of their own in the free option of the prompt; where it has none, add an option for that. Where it holds fewer options than there are rules, offer the most useful ones, and put the others in the text before it, numbered, for the person to name in the free option. With a single rule, the other option is to write none. Where there is no such prompt, ask the same as a numbered list in the text.

A rule that contradicts an active one is not one of these options: show the two side by side, in a question of its own in the same prompt, and let the person keep the active one, replace it, or leave both out.

## Writing

Write only what the person chose or wrote; without an answer, nothing. A rule that they wrote in the answer is first compared with the active ones, as the others were. Each goes in its section, in the style of the rules already there, with its source: the decision of the person and its day, or the ADR that holds it. An active rule that was replaced or left out is revoked, never erased.

Make one commit of it all, in the way the project commits: its branch, its hooks, the form of its messages. Only the contract goes in it, whatever else changed in the tree; when the contract already had changes that were not committed, ask before you include them. A contract that the settings keep outside the repository of the code has no commit.

## The answer

One line: the rules written or revoked, each with its section, and the commit. Then go back to the work in progress.
