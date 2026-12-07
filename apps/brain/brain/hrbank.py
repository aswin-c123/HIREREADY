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
    "pressure": {"title": "Working under pressure", "question": "Tell me about a time you had to deliver something under a tight deadline. How did you manage it?", "key_points": STAR},
    "mistake": {"title": "A mistake you made", "question": "Tell me about a mistake you made in your work or studies. What did you do next?", "key_points": STAR},
    "feedback": {"title": "Receiving feedback", "question": "Tell me about a piece of critical feedback you received. How did you respond to it?", "key_points": STAR},
    "learning": {"title": "Learning something quickly", "question": "Tell me about a time you had to learn something new quickly. How did you go about it?", "key_points": STAR},
    "leadership": {"title": "Taking the lead", "question": "Tell me about a time you took the lead without being asked. What happened?", "key_points": STAR},
    "proud": {"title": "Work you are proud of", "question": "What is the piece of work you are most proud of, and why?", "key_points": [
        "Names one specific piece of work", "Explains their own contribution", "Says what the result was and why it mattered"]},
    "priorities": {"title": "Choosing priorities", "question": "You have three urgent tasks and time for only two. How do you decide?", "key_points": [
        "Weighs impact and urgency", "Communicates early with the people affected", "Gives an example or a clear method"]},
    "unclear": {"title": "Unclear requirements", "question": "What do you do when a task is unclear and the person who asked is busy?", "key_points": [
        "Writes down assumptions and questions", "Makes safe progress without guessing on risky parts", "Confirms the understanding early"]},
    "motivation": {"title": "What motivates you", "question": "What kind of work gives you energy, and what drains it?", "key_points": [
        "Gives a concrete example of motivating work", "Is honest about what is harder for them", "Connects it to this role"]},
    "change": {"title": "When plans change", "question": "Tell me about a time the plan changed late. What did you do?", "key_points": STAR},
    "helping": {"title": "Helping a teammate", "question": "Tell me about a time you helped someone who was stuck. How did you go about it?", "key_points": STAR},
    "closing": {
        "title": "Your questions for us",
        "question": "Before we finish, do you have any questions for me?",
        "key_points": [],
    },
}

# which HR items each interview type uses, in order of preference
HR_ORDER = {
    "hr": ["why_role", "strengths", "teamwork", "conflict", "weakness", "failure", "pressure", "feedback", "goals", "mistake",
           "learning", "leadership", "proud", "priorities", "unclear", "motivation", "change", "helping"],
    "technical": ["teamwork", "failure", "pressure"],
    "mixed": ["teamwork", "why_role", "conflict", "failure", "strengths", "pressure", "weakness", "goals"],
}

SOFT_WORDS = ("communicat", "team", "collaborat", "leadership", "problem solving", "problem-solving", "attitude", "learn",
              "motivat", "fast-paced", "self-starter", "ownership", "adaptab", "interpersonal", "detail")

ACKS = ["Okay, thank you.", "Alright.", "Got it, thanks.", "I see.", "Okay.", "Thanks for that."]
