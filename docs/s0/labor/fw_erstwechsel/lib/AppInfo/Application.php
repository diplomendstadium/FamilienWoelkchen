<?php
declare(strict_types=1);
// Labor-Prototyp (S0), nicht Teil einer Freigabe.
namespace OCA\FwErstwechsel\AppInfo;

use OCA\DAV\Events\SabrePluginAddEvent;
use OCA\FwErstwechsel\Listener\DavListener;
use OCA\FwErstwechsel\Middleware\ErstwechselMiddleware;
use OCP\AppFramework\App;
use OCP\AppFramework\Bootstrap\IBootContext;
use OCP\AppFramework\Bootstrap\IBootstrap;
use OCP\AppFramework\Bootstrap\IRegistrationContext;
use OCP\IConfig;

class Application extends App implements IBootstrap {
	public const APP_ID = 'fw_erstwechsel';

	public function __construct() {
		parent::__construct(self::APP_ID);
	}

	public static function istGesperrt(IConfig $config, ?string $uid): bool {
		return $uid !== null && $config->getUserValue($uid, self::APP_ID, 'required', '0') === '1';
	}

	public function register(IRegistrationContext $context): void {
		// global = true: gilt für die Controller aller Apps und des Kerns
		$context->registerMiddleware(ErstwechselMiddleware::class, true);
		$context->registerEventListener(SabrePluginAddEvent::class, DavListener::class);
	}

	public function boot(IBootContext $context): void {
	}
}
