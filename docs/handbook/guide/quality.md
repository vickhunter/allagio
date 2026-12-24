# Quality scenarios

Every target is `Recommended` unless the last column names a rule. A scenario with no check is a wish, so each one says how to check it.

| Code | When | Allagio must | How to check |
|---|---|---|---|
| **QS01** Trust | An agent tries to do more than its owner allowed | Refuse or wait, every time, and leave no partial deal | Automated test for each step and each choice |
| **QS02** Trust | The other side's agent writes instructions inside its terms or messages | Treat them as text, never as instructions | Test with hostile text in every free-text field |
| **QS03** Privacy | Any message passes between parties | Carry no email, phone number, address or visitor data ([PV01](../v1/privacy.md)) | Scan every message type in the test suite |
| **QS04** Reliability | The same request arrives twice | Act once and give the same answer | Repeat every write in the tests |
| **QS05** Reliability | A deal has ended | Keep its links working ([PT07](../v1/proof.md)) | Follow the link of a stopped deal |
| **QS06** Ease of use | A new agent reads only the public instructions | Reach a first proposed deal without help | Independent agent run before each release |
| **QS07** Clarity | A request is refused | Say which rule stopped it and what to do next | Review each refusal message |
| **QS08** Traceability | Someone asks why the product behaves this way | Point to one rule code and one decision | The check in this folder |
| **QS09** Money | A payment is recorded | Match the agreed amount exactly, in the agreed currency | Tests with currencies that have 0, 2 and 3 decimals |
