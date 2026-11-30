<?php
declare(strict_types=1);
// Labor-Prototyp (S0): leitet Seiten zum Wechsel um und weist APIs mit 403 ab.
namespace OCA\FwErstwechsel\Middleware;

use OCA\FwErstwechsel\AppInfo\Application;
use OCA\FwErstwechsel\Controller\WechselController;
use OCP\AppFramework\Controller;
use OCP\AppFramework\Http\JSONResponse;
use OCP\AppFramework\Http\RedirectResponse;
use OCP\AppFramework\Http\Response;
use OCP\AppFramework\Middleware;
use OCP\AppFramework\OCS\OCSForbiddenException;
use OCP\AppFramework\OCSController;
use OCP\IConfig;
use OCP\IRequest;
use OCP\IURLGenerator;
use OCP\IUserSession;

class GesperrtException extends \Exception {
}

class ErstwechselMiddleware extends Middleware {
	public function __construct(
		private IUserSession $session,
		private IConfig $config,
		private IRequest $request,
		private IURLGenerator $url,
	) {
	}

	public function beforeController(Controller $controller, string $methodName): void {
		if ($controller instanceof WechselController) {
			return;
		}
		if ($controller instanceof \OC\Core\Controller\LoginController && $methodName === 'logout') {
			return;
		}
		if (Application::istGesperrt($this->config, $this->session->getUser()?->getUID())) {
			throw new GesperrtException();
		}
	}

	public function afterException(Controller $controller, string $methodName, \Exception $exception): Response {
		if (!($exception instanceof GesperrtException)) {
			throw $exception;
		}
		if ($controller instanceof OCSController) {
			throw new OCSForbiddenException('Passwortwechsel erforderlich');
		}
		if (str_contains($this->request->getHeader('Accept'), 'html') && $this->request->getMethod() === 'GET') {
			return new RedirectResponse($this->url->linkToRoute('fw_erstwechsel.wechsel.zeigen'));
		}
		return new JSONResponse(['message' => 'Passwortwechsel erforderlich'], 403);
	}
}
