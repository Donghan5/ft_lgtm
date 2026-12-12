Vagrant.configure("2") do |config|
  config.vm.box = "bento/ubuntu-24.04"
  config.vm.box_version = "202510.26.0"
  config.vm.box_check_update = false

  config.vm.hostname = "ft-lgtm"
  config.vm.network "private_network", ip: "192.168.56.10"

  config.vm.provider "virtualbox" do |vb|
    vb.name = "ft_lgtm"
    vb.cpus = 6
    vb.memory = 12_288
  end

  config.vm.provision "shell", inline: "apt-get update && apt-get install -y --no-install-recommends make"
end
