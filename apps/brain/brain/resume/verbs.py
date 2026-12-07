"""Words a resume line can open with."""
import re

STRONG_VERBS = set("""achieved added administered analysed analyzed architected automated benchmarked boosted built cached cleaned coded collaborated
completed configured connected containerised containerized coordinated created cut debugged decreased defined delivered deployed designed developed diagnosed
documented drove eliminated enabled engineered enhanced established evaluated expanded extended fixed generated hardened identified implemented improved
increased indexed instrumented integrated introduced investigated launched led maintained managed measured mentored migrated modelled modeled modularised
modularized monitored optimised optimized orchestrated organised organized owned packaged parallelised parallelized planned processed profiled programmed
prototyped published raised rebuilt reduced refactored released removed replaced reported researched resolved restructured reviewed rewrote scaled secured
shipped simplified solved spearheaded standardised standardized streamlined structured supervised tested trained tuned unified upgraded validated verified
visualised visualized contributed partnered collaborate partner investigate contribute support set operated moved studied stored split closed balanced traced served ran exposed kept fetched scheduled practised practiced compressed recovered applied escalated executed prepared provided wrote won earned ranked presented taught supported test write design build develop lead""".split())
# openings that say little
WEAK = re.compile(r"(?i)^(worked (on|with)|work (on|with)|made|did|helped|assisted|responsible for|involved in|participated in|used|was |were |got |learn(ed|t)|explored|familiar with|handled)\b")
