SHELL := /bin/bash
.DEFAULT_GOAL := all
.NOTPARALLEL:

.PHONY: all install deploy tools lint test test-integration scan check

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
