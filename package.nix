{ buildGoModule, lib }:

buildGoModule {
  pname = "caddy-opnsense-blocker";
  version = "0.1.0";

  src = lib.cleanSource ./.;

  subPackages = [ "cmd/caddy-opnsense-blocker" ];
  vendorHash = "sha256-xS1nuEjnpkKbmresj35UtNOps0dotgPCQn/bjRYp8Xk=";
  env.CGO_ENABLED = 0;

  meta = with lib; {
    description = "Real-time Caddy log ingestion with manual review and OPNsense blocking";
    homepage = "https://git.dern.ovh/infrastructure/caddy-opnsense-blocker";
    license = licenses.mit;
    mainProgram = "caddy-opnsense-blocker";
    platforms = platforms.linux;
  };
}
