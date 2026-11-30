<?php
declare(strict_types=1);
// Labor-Prototyp (S0): hängt das Sperr-Plugin in jeden DAV-Server ein.
namespace OCA\FwErstwechsel\Listener;

use OCA\DAV\Events\SabrePluginAddEvent;
use OCA\FwErstwechsel\Dav\SperrPlugin;
use OCP\EventDispatcher\Event;
use OCP\EventDispatcher\IEventListener;
use OCP\IConfig;
use OCP\IUserSession;

/** @template-implements IEventListener<SabrePluginAddEvent> */
class DavListener implements IEventListener {
	public function __construct(private IConfig $config, private IUserSession $session) {
	}

	public function handle(Event $event): void {
		if ($event instanceof SabrePluginAddEvent) {
			$event->getServer()->addPlugin(new SperrPlugin($this->config, $this->session));
		}
	}
}
