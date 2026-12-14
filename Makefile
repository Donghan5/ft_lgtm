SHELL := /bin/bash
.DEFAULT_GOAL := all
.NOTPARALLEL:

.PHONY: all install deploy tools lint test test-integration scan check preview preview-stop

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

# Temporary browser preview until MS7 (scripts/preview.sh); not part of all.
preview:
	scripts/preview.sh start

preview-stop:
	scripts/preview.sh stop
