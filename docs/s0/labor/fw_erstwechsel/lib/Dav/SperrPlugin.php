<?php
declare(strict_types=1);
// Labor-Prototyp (S0): weist jede DAV-Anfrage eines gesperrten Kontos ab.
namespace OCA\FwErstwechsel\Dav;

use OCA\FwErstwechsel\AppInfo\Application;
use OCP\IConfig;
use OCP\IUserSession;
use Sabre\DAV\Exception\Forbidden;
use Sabre\DAV\Server;
use Sabre\DAV\ServerPlugin;

class SperrPlugin extends ServerPlugin {
	public function __construct(private IConfig $config, private IUserSession $session) {
	}

	public function initialize(Server $server): void {
		// nach der Authentifizierung (Priorität 10), vor allen Methoden
		$server->on('beforeMethod:*', [$this, 'pruefen'], 20);
	}

	public function pruefen(): void {
		if (Application::istGesperrt($this->config, $this->session->getUser()?->getUID())) {
			throw new Forbidden('Passwortwechsel erforderlich');
		}
	}
}
