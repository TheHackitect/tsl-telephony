#!/bin/bash
set -e
if [ -f "/opt/TSL-Telephony-Desktop/chrome-sandbox" ]; then
  chown root:root "/opt/TSL-Telephony-Desktop/chrome-sandbox" || true
  chmod 4755 "/opt/TSL-Telephony-Desktop/chrome-sandbox" || true
fi
update-alternatives --install /usr/bin/tsl-telephony-desktop tsl-telephony-desktop /opt/TSL-Telephony-Desktop/tsl-telephony-desktop 100 || true
