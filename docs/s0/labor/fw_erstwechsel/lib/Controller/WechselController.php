<?php
declare(strict_types=1);
// Labor-Prototyp (S0): Seite für den Wechsel des Initialpassworts.
namespace OCA\FwErstwechsel\Controller;

use OCA\FwErstwechsel\AppInfo\Application;
use OCP\AppFramework\Controller;
use OCP\AppFramework\Http\Attribute\FrontpageRoute;
use OCP\AppFramework\Http\Attribute\NoAdminRequired;
use OCP\AppFramework\Http\Attribute\NoCSRFRequired;
use OCP\AppFramework\Http\Attribute\NoTwoFactorRequired;
use OCP\AppFramework\Http\RedirectResponse;
use OCP\AppFramework\Http\TemplateResponse;
use OCP\HintException;
use OCP\IConfig;
use OCP\IRequest;
use OCP\IURLGenerator;
use OCP\IUserManager;
use OCP\IUserSession;

class WechselController extends Controller {
	public function __construct(
		IRequest $request,
		private IUserSession $session,
		private IUserManager $users,
		private IConfig $config,
		private IURLGenerator $url,
	) {
		parent::__construct(Application::APP_ID, $request);
	}

	#[NoAdminRequired]
	#[NoCSRFRequired]
	#[NoTwoFactorRequired]
	#[FrontpageRoute(verb: 'GET', url: '/')]
	public function zeigen(string $fehler = ''): TemplateResponse {
		return new TemplateResponse(Application::APP_ID, 'wechsel', ['fehler' => $fehler], TemplateResponse::RENDER_AS_GUEST);
	}

	#[NoAdminRequired]
	#[NoTwoFactorRequired]
	#[FrontpageRoute(verb: 'POST', url: '/')]
	public function wechseln(string $alt, string $neu): RedirectResponse|TemplateResponse {
		$user = $this->session->getUser();
		if ($user === null || !Application::istGesperrt($this->config, $user->getUID())) {
			return new RedirectResponse($this->url->linkToDefaultPageUrl());
		}
		if ($this->users->checkPassword($user->getUID(), $alt) === false) {
			return $this->zeigen('Bisheriges Passwort falsch');
		}
		if ($alt === $neu) {
			return $this->zeigen('Neues Passwort muss sich unterscheiden');
		}
		try {
			if (!$user->setPassword($neu)) {
				return $this->zeigen('Passwort nicht gesetzt');
			}
		} catch (HintException $e) {
			return $this->zeigen($e->getHint());
		}
		$this->config->deleteUserValue($user->getUID(), Application::APP_ID, 'required');
		return new RedirectResponse($this->url->linkToRoute('core.TwoFactorChallenge.selectChallenge'));
	}
}
