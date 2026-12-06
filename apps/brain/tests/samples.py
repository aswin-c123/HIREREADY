"""Synthetic job descriptions and resumes. Invented for testing: none is a real person's resume."""

JD = """Junior Backend Engineer

You will build and maintain REST APIs for our hiring platform, work with SQL databases and ship with a small team.

Requirements
- Java or Python
- REST API design
- SQL and relational databases
- Data structures and algorithms
- Good communication and teamwork

Nice to have
- Docker
- Spring Boot
"""

RESUME = """Asha Verma
B.Tech Computer Science, final year

Projects
- Library management system: built with Spring Boot and MySQL for 500 members, with books, members and loans tables
- Job portal: led a team of 3 to build a job portal in Java for the final year project
- Reduced report page load time by caching frequent queries
- Chat app in Python using sockets

Skills
Java, Python, SQL, MySQL, Git, Spring Boot, HTML, CSS

Internship
2 months at a small software company, fixed bugs in a Java web application and wrote unit tests
"""

BANK = [
    {"id": "b1", "topic": "Operating systems", "stem": "What happens to a process when it waits for an I/O operation to finish?",
     "answer": "It moves to the blocked state", "explanation": "A process waiting for I/O is moved from running to blocked. When the device raises an interrupt, the handler moves it to ready, and the scheduler later picks it to run."},
]
