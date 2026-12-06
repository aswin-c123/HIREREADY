# Aptitude content

The API serves questions from Postgres. These files are what gets imported.

| File | What it holds |
| --- | --- |
| `taxonomy.yaml` | Subjects and topics. `live: false` shows a subject as "coming soon". |
| `exams.yaml` | Ready-made exams and the marking rule. |
| `questions/<topic>.jsonl` | One question per line. Generated, do not edit by hand. |

## Importing

```
cd apps/api
go run ./cmd/seed-aptitude -dry   # validate only
go run ./cmd/seed-aptitude        # write to the database in one transaction
```

Re-running is safe: questions are matched by their stable `key`, and a question that disappears from the files is retired, not deleted.

## Regenerating the questions

`questions/*.jsonl` is built offline from two public datasets. Download both, then:

```
go run ./cmd/aptitude-ingest -mathqa MathQA.zip -aqua train.json
```

- MathQA: https://math-qa.github.io/ (`MathQA.zip`)
- AQuA-RAT: https://github.com/google-deepmind/AQuA (`train.json`)

A question is kept only when its MathQA formula reproduces the marked answer, AQuA-RAT agrees on the numbers, options and key, the text is free of encoding damage, a written solution exists, and it fits one topic cleanly. The tool prints how many rows each rule removed. Review the diff before committing.

To add a subject later (verbal, logical): add its topics to `taxonomy.yaml`, produce `questions/<topic>.jsonl` in the same format, set `live: true`, and run the seed command.
