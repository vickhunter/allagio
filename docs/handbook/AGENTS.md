# Rules for agents working from this handbook

1. Read the module page for your task before you write code. Cite the rule codes you implement in the pull request.
2. Never edit a rule to match the code. Report the difference in [gaps](architecture/gaps.md): the rule, the file, and what each one says. A person chooses.
3. Never mark a rule `Confirmed` yourself. Only the owner confirms, and the confirmation needs a dated row in [decisions](decisions.md).
4. If no rule covers your case, write one here first, with a line in [answers to check](to-confirm.md). Tag it `Recommended` if you would build it. Do not invent a rule in code.
   Tag it `Proposal` and ask the owner if you are not sure, if it goes against a `Confirmed` rule, or if it would spend money, delete people's data, submit to a store or publish in the owner's name.
5. Keep a rule change and the code that follows it in separate pull requests.
6. Keep the protocol and Allagio apart. A rule that any host would need goes to the protocol. A rule about Allagio's product, defaults or hosting stays here.
7. Write technical choices that are hard to reverse as a record in [technical decisions](technical-decisions/README.md).
8. This repository is public. Do not add personal data, credentials, private conversations or business strategy.
