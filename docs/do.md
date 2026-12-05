Project Specification Document: AI-Powered Interview Preparation Platform
1. Executive Summary & Vision
An all-in-one, adaptive interview preparation web application designed for individual students and job seekers. The platform unifies structured self-paced learning, timed assessments, curated DSA practice, real-time 1v1 competitive coding battles, ATS resume evaluation, and live voice-enabled AI mock interviews into a single cohesive workflow—feeding all performance metrics into a central readiness dashboard.
Core Tech Stack
Frontend: Next.js (App Router), React, TypeScript, Tailwind CSS, shadcn/ui, and GSAP (@gsap/react + ScrollTrigger) for UI transitions and scroll-driven animations.
Backend: Go (REST API + Gorilla/Coder WebSockets for real-time 1v1 coding rooms and live AI interview sessions).
Database: PostgreSQL (relational storage for users, questions, submissions, exam analytics, resume parses, and interview transcripts).
Code Execution: Isolated sandbox execution configured for Python in Version 1 (via an external sandbox API or browser-side Pyodide, abstracted behind a clean Go CodeRunner interface so additional languages like C++, Java, and Go can be added in later versions).
2. Target Audience & User Roles
Primary Role — Student / Job Seeker: Individual learners preparing for campus placements or off-campus technical roles. No institutional/admin portal is required in Version 1; all progress tracking, exams, and analytics are self-driven and saved to the user's personal dashboard.
3. Complete Module Breakdown & Functional Requirements
Module 1: Main Readiness Dashboard
Unified Progress Hub: Aggregates exam scores from Aptitude and Core Subjects, DSA roadmap completion percentage, 1v1 competitive win/loss rating, latest ATS resume score, and AI mock interview ratings.
Weak-Area Recommendations: Highlights topics with low accuracy or slow average response times and links directly to targeted practice sets.
Activity & Streak Tracker: Daily problem-solving streaks, recent submissions, and quick-resume buttons for unfinished DSA topics or mock interviews.
Module 2: Aptitude Preparation (IndiaBix-Style)
Learn Mode (Topic-Wise Practice):
Categorized into Quantitative Aptitude, Logical Reasoning, and Verbal Ability, broken down into granular topics (e.g., Percentages, Time & Work, Blood Relations, Syllogisms).
Displays paginated practice questions with immediate answer verification, shortcut formulas, and step-by-step explanations.
Exam Mode (Randomized Timed Tests):
Generates randomized mock tests across selected topics or full-syllabus placement patterns with a countdown timer.
On submission, calculates accuracy, percentile/score, and time per question, pushing the results directly to the Main Dashboard.
Module 3: Core CS Subjects
Structured Subject Hierarchy: Organized by Subject (Operating Systems, DBMS, Computer Networks, OOPs, System Design Fundamentals) \rightarrow Topic \rightarrow Subtopic.
Mock Notes & Study Material: Concise, revision-ready study notes and cheat sheets attached to each subtopic.
Practice & Mock Exams:
Subtopic-wise conceptual MCQs and interview-style questions with detailed explanations.
Timed subject-specific or multi-subject mock exams that log weak subtopics and report results to the Main Dashboard.
Module 4: Structured DSA Coding Round (NeetCode-Style)
Visual Dependency Roadmap:
Structured topic tree/graph (Arrays & Hashing \rightarrow Two Pointers \rightarrow Stack \rightarrow Binary Search \rightarrow Linked List \rightarrow Trees \rightarrow Graphs \rightarrow Dynamic Programming, etc.) showing completion progress per node.
Split-Pane Coding Workspace:
Left Pane: Problem description, constraints, examples, expected output, collapsible progressive hints, and submission history.
Right Pane: Monaco code editor pre-configured for Python (v1), custom test-case input console, sample test runner, and final "Submit" evaluation against hidden test cases.
Completion Verification: Problems are marked as verified/completed in PostgreSQL only after passing all hidden test cases, automatically updating the DSA roadmap node and Main Dashboard.
Module 5: 1v1 Competitive Coding Arena
Real-Time Matchmaking & Rooms (Go WebSockets):
Quick Match: Pairs two online users of similar skill rating on the same Python DSA problem.
Private Room: Generates a shareable room code/link so two friends can challenge each other directly.
Live Match State & Scoring:
Synchronized countdown timer, live opponent status indicators (e.g., Coding, Running Tests, Submitted), and anti-cheat tab-switch warnings.
Winner Determination: Ranked first by number of passed test cases, then by faster completion time, and finally by execution runtime / time-complexity efficiency.
Module 6: ATS Resume Reviewer
Upload & Parsing: Users upload their resume (PDF) alongside a pasted or uploaded target Job Description (JD).
ATS Compatibility & Gap Analysis:
Computes an ATS Match Score comparing resume keywords, technical skills, and experience against the JD.
Outputs actionable improvement recommendations: missing JD keywords, weak action verbs, formatting issues, and section-by-section optimization tips.
Stores parsed resume structured data (projects, skills, experience) so the AI Interview module can reuse it seamlessly.
Module 7: Live Voice AI Mock Interview (HackerRank Chakra-Style)
Context-Aware Setup: User selects interview type (Technical, HR / Behavioral, or Mixed) and optionally attaches their parsed Resume and target Job Description.
Live Two-Way Voice Loop:
AI Speech (TTS): The AI interviewer speaks questions aloud with realistic conversational pacing.
Candidate Speech (STT): User answers via microphone with live transcription preview (plus optional text fallback if mic access is unavailable).
Adaptive Follow-Ups: The AI dynamically asks follow-up questions based on the candidate's spoken answer, claimed resume projects, JD requirements, and HR behavioral scenarios.
Post-Interview Evaluation Report:
Breaks down the session question-by-question with individual scores, what went well, missing technical/behavioral points, and concrete examples of how to improve each answer.
4. End-to-End User Workflow
1. Sign Up & Onboarding: User registers/logs in and lands on the Main Dashboard (initially showing baseline 0% progress across modules).
2. Resume Calibration: User uploads their resume and a target JD in the ATS Resume Reviewer, gets their ATS score + improvement checklist, and saves their parsed profile.
3. Foundation Building (Aptitude & Core CS): User reads Core CS mock notes, practices topic-wise Aptitude/CS questions, and takes timed Exam Mode tests—watching scores populate the Main Dashboard.
4. DSA Mastery & 1v1 Battles: User progresses through the NeetCode-style DSA tree in Python, verifies solutions against hidden test cases, and enters 1v1 Competitive Coding rooms to test speed and complexity under pressure.
5. Final Readiness Check (Voice AI Interview): User launches a live voice mock interview tailored to their resume and target JD, completes the technical + HR conversation, reviews the per-question improvement report, and loops back to weak areas flagged on the dashboard.
