import os
import sys

sys.path.insert(0, os.path.dirname(os.path.dirname(os.path.realpath(__file__))))
from run import main

sys.exit(main(["muse", "subagent_start"]))
