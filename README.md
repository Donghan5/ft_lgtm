# FT_LGTM
--
This project has been created as part of the 42 curriculum by `donghank` and `pzinurov`.
--
Outer circle Project at 42. Using `Loki`, `Grafana`, `Tempo` and `Mimir` to enhance observability.
Looks Good To Me !
--

## Instructions

Run everything inside the VM:

```sh
vagrant up
vagrant ssh
sudo apt-get install -y make   # the base box has no make
cd /vagrant
make          # install packages and k3s, add the hostnames to the VM's /etc/hosts, deploy
make check    # cluster checks
```

To open the sites from the host machine, add this line to its hosts file
(`/etc/hosts`, or `C:\Windows\System32\drivers\etc\hosts`):

```
192.168.56.10 lgtm.local grafana.lgtm.local ipfs.lgtm.local
```

Development gates (inside the VM): `make tools` once, then `make lint`, `make test`, `make test-integration`,
`make scan`.
