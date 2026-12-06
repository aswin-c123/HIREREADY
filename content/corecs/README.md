# Core CS content

Questions come from **CS-Bench** (https://huggingface.co/datasets/CS-Bench/CS-Bench), licensed
**CC BY-NC 4.0: non-commercial use only**. If HireReady is ever monetised, remove this content or get a
different licence. The credit is shown on the Core CS sources page.

Rebuild the question files (needs `en_test.jsonl` and `en_valid.jsonl` from the dataset's `CS-Bench/English` folder):

    cd apps/api
    go run ./cmd/corecs-ingest -in <folder with the two files> -out ../../content/corecs/questions
    go run ./cmd/seed-aptitude -dir ../../content/corecs

Kept: English multiple-choice questions in operating systems, computer networks and computer organization.
Dropped, with the reason counted: damaged or non-English text, options or stems that refer to option letters
(they break when options are shuffled), duplicate options, repeated questions. Explanations that cite option
letters are removed but the question stays. Only the dataset's "Reasoning" questions have explanations.

The dataset was translated from Chinese exams, so some wording is awkward. Students can report a question;
five distinct reports hide it.

Difficulty is not in the dataset; every question is stored as "medium" and the screens do not show it.
