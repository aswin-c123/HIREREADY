"""Resume review: read a resume, score it against a job, suggest changes, and write the new file.

Reading (parse), keywords, scoring and file writing are plain code: they give the same result every time and work
when the language model is off. Only the wording of suggestions uses the model, and code checks every line of it.
"""
