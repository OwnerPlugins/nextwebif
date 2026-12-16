"""Starts the real bridge.py with fake enigma2 modules on a Unix socket."""
import os, sys
here = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, os.path.join(here, "stubs"))
sys.path.insert(0, os.path.join(here, "..", "NextWebif"))
import bridge
bridge.SOCKET = sys.argv[1] if len(sys.argv) > 1 else "/tmp/nwb.sock"
from Screens.InfoBar import InfoBar
bridge.start(InfoBar.instance.session)
from twisted.internet import reactor
reactor.run()
