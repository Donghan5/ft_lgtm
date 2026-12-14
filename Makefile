SHELL := /bin/bash
.DEFAULT_GOAL := all
.NOTPARALLEL:

.PHONY: all install deploy tools lint test test-integration scan check browser

all: install deploy

install:
	scripts/install.sh

deploy:
	scripts/deploy.sh

tools:
	scripts/install-tools.sh

lint:
	scripts/lint.sh

test:
	scripts/test.sh

test-integration:
	scripts/test-integration.sh

scan:
	scripts/scan.sh

check:
	scripts/check.sh

# Runs on the host, not in the VM: opens Firefox through a SOCKS proxy into the VM (scripts/browser.sh).
# make browser URL=http://grafana.lgtm.local opens another page.
browser:
	scripts/browser.sh $(URL)
