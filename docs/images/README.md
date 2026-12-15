# README images

The screenshots and the onboarding GIF are made in a throwaway sandbox, never
against a real home directory, so they hold no personal data.

1. Build `ferry` and make a fake home with Firefox, Chrome and Brave profiles:

   ```sh
   make build
   go run ./tools/fakeprofiles -home /home/demo
   cp -r /home/demo/.config/google-chrome /home/demo/.config/BraveSoftware/Brave-Browser
   printf '[Default Applications]\nx-scheme-handler/https=firefox.desktop\n' > /home/demo/.config/mimeapps.list
   mkdir -p /home/demo/bin /home/demo/work && cp bin/ferry /home/demo/bin/
   printf '#!/bin/sh\nexit 0\n' > /home/demo/bin/systemctl && chmod +x /home/demo/bin/systemctl   # stub, so no real timers are installed
   ```

2. Onboarding GIF ([agg](https://github.com/asciinema/agg) renders the cast):

   ```sh
   python3 scripts/media/record_onboarding.py /tmp/onboard.cast
   agg --font-family "JetBrains Mono" --font-size 15 --line-height 1.3 \
     --theme 0b1f2a,f5f1e8,0b1f2a,f87171,2dd4bf,fbbf24,60a5fa,c084fc,22d3ee,e5e7eb,475569,f87171,5eead4,fde68a,93c5fd,d8b4fe,67e8f9,ffffff \
     --idle-time-limit 3 --last-frame-duration 4 /tmp/onboard.cast docs/images/onboarding.gif
   ```

3. Dashboard screenshots: run one sync so there is status to show, then start
   the dashboard as a separate user that owns `/home/demo` (Ferry would
   otherwise see the screenshot browser as a running Chrome):

   ```sh
   (cd /home/demo/work && HOME=/home/demo ferry sync)
   su demo -c 'cd /home/demo/work && HOME=/home/demo ferry dashboard --no-open'
   npm i puppeteer-core
   node scripts/media/shoot_dashboard.js "http://127.0.0.1:7878/?token=…" docs/images
   ```
