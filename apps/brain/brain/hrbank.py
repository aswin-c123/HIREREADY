"""Standard HR interview questions with what a good answer contains.

Written for HireReady (not copied from any dataset). Each entry is the question to ask and the points
the grader looks for. These are labelled "AI judgement" in reports, because there is no single correct answer.
"""
from __future__ import annotations

STAR = [
    "Describes one specific situation, not a general habit",
    "Explains what they personally did",
    "States the result or outcome",
    "Reflects on what they learned",
]

HR: dict[str, dict] = {
    "intro": {
        "title": "Introduce yourself and why this role",
        "question": "Could you start by telling me a little about yourself, and why this role interests you?",
        "key_points": [
            "Says who they are: studies, background or experience",
            "Mentions one concrete project, skill or result",
            "Explains why this role or company",
        ],
    },
    "teamwork": {
        "title": "A time you worked in a team",
        "question": "Tell me about a time you worked in a team and something went wrong. What did you do?",
        "key_points": STAR,
    },
    "conflict": {
        "title": "Handling disagreement",
        "question": "Tell me about a time you disagreed with someone you were working with. How did you handle it?",
        "key_points": STAR,
    },
    "failure": {
        "title": "A time something failed",
        "question": "Tell me about a time a project or task did not go as planned. What happened and what did you take from it?",
        "key_points": STAR,
    },
    "strengths": {
        "title": "Your strengths",
        "question": "What would you say is your strongest skill, and can you give me an example of using it?",
        "key_points": [
            "Names one clear strength",
            "Backs it with a specific example",
            "Links it to the work in this role",
        ],
    },
    "weakness": {
        "title": "An area you are improving",
        "question": "What is one area you are working to improve, and what are you doing about it?",
        "key_points": [
            "Names a real, specific weakness",
            "Describes concrete steps they are taking",
            "Shows progress or self-awareness",
        ],
    },
    "why_role": {
        "title": "Why this role",
        "question": "Why do you want this particular role, and what do you hope to learn in it?",
        "key_points": [
            "Gives reasons specific to this job, not generic ones",
            "Connects their skills or projects to the role",
            "Says what they want to learn or contribute",
        ],
    },
    "goals": {
        "title": "Where you want to grow",
        "question": "Where do you want to be in a few years, and how does this role help you get there?",
        "key_points": [
            "States a realistic goal",
            "Links it to skills this role would build",
            "Shows commitment to learning",
        ],
    },
    "closing": {
        "title": "Your questions for us",
        "question": "Before we finish, do you have any questions for me?",
        "key_points": [],
    },
}

# which HR items each interview type uses, in order of preference
HR_ORDER = {
    "hr": ["why_role", "strengths", "teamwork", "conflict", "weakness", "failure", "goals"],
    "technical": ["teamwork", "failure"],
    "mixed": ["teamwork", "conflict", "failure"],
}

SOFT_WORDS = ("communicat", "team", "collaborat", "leadership", "problem solving", "problem-solving", "attitude", "learn",
              "motivat", "fast-paced", "self-starter", "ownership", "adaptab", "interpersonal", "detail")

DSA_TOPICS = [
    "arrays and hash maps and when you would choose each",
    "stacks and queues and a real use for each",
    "time complexity and how you would compare two solutions",
    "linked lists compared with arrays",
    "recursion and when it becomes a problem",
    "sorting and how you would choose an algorithm",
    "trees or graphs and one problem they solve",
]

ACKS = ["Okay, thank you.", "Alright.", "Got it, thanks.", "I see.", "Okay.", "Thanks for that."]
