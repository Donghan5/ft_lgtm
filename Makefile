SHELL := /bin/bash
.DEFAULT_GOAL := all
.NOTPARALLEL:

VM_TARGETS := all clean re install deploy tools lint test test-integration scan check check-failures

.PHONY: $(VM_TARGETS) browser password

# The repository is mounted at /vagrant inside the VM. Anywhere else is the host, which may have no root
# (42 school computers): every target except browser and password runs inside the VM through Vagrant.
ifeq ($(CURDIR),/vagrant)

all: install deploy

# Removes build output and caches only: the cluster, its data and what make tools installed stay.
clean:
	scripts/clean.sh

# .NOTPARALLEL keeps the order.
re: clean all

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

# Injects one infrastructure fault at a time and restores it. Run after check, on the development VM.
check-failures:
	scripts/check-failures.sh

else

define run_in_vm
	vagrant up
	vagrant ssh -c 'cd /vagrant && make $@'
endef

$(filter-out all re,$(VM_TARGETS)):
	$(run_in_vm)

# A host without Firefox or a display still deploys successfully.
all re:
	$(run_in_vm)
	@scripts/grafana-password.sh
	@if [[ -n "$$DISPLAY$$WAYLAND_DISPLAY" ]] && command -v firefox >/dev/null; then scripts/browser.sh $(URL); \
	else echo "No Firefox or no display: open http://lgtm.local as described in README.md"; fi

endif

password:
	scripts/grafana-password.sh

# Runs on the host, not in the VM: opens Firefox through a SOCKS proxy into the VM (scripts/browser.sh).
# make browser URL=http://grafana.lgtm.local opens another page.
browser:
	scripts/browser.sh $(URL)
