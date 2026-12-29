import XCTest

/// Parcours réel : l'application parle au vrai serveur, sur http://localhost:8080 (voir scripts/test-ios.sh).
/// Chaque écran est enregistré dans le dossier KIZUNA_SHOTS, pour être relu.
@MainActor
final class JourneyTests: XCTestCase {
    private var app: XCUIApplication!

    private func launch(_ arguments: String...) {
        app = XCUIApplication()
        app.launchArguments = ["-AppleLanguages", "(fr)", "-AppleLocale", "fr_FR"] + arguments
        app.launch()
    }

    private func shot(_ name: String) {
        let image = XCUIScreen.main.screenshot()
        let attachment = XCTAttachment(screenshot: image)
        attachment.name = name
        attachment.lifetime = .keepAlways
        add(attachment)
        guard let folder = ProcessInfo.processInfo.environment["KIZUNA_SHOTS"] else { return }
        do { try image.pngRepresentation.write(to: URL(fileURLWithPath: folder).appendingPathComponent(name + ".png")) }
        catch { print("Capture \(name) non écrite : \(error)") }
    }

    private func expect(_ element: XCUIElement, _ what: String, timeout: TimeInterval = 15, line: UInt = #line) {
        if element.waitForExistence(timeout: timeout) { return }
        shot("echec-ligne-\(line)")
        XCTFail("Introuvable : \(what)\n\(app.debugDescription)", line: line)
    }

    private func type(_ text: String, in field: XCUIElement, _ what: String) {
        expect(field, what)
        field.tap()
        field.typeText(text)
    }

    /// iOS propose d'enregistrer le mot de passe quelques secondes après l'inscription. Sa fenêtre couvre l'application.
    private func closePasswordPrompt(over element: XCUIElement) {
        let system = XCUIApplication(bundleIdentifier: "com.apple.springboard")
        for _ in 1...10 where !element.isHittable {
            let later = ["Not Now", "Plus tard", "Pas maintenant"].flatMap { [app.buttons[$0], system.buttons[$0]] }.first { $0.exists }
            // La fenêtre appartient parfois à un processus que le test ne voit pas : on touche alors la place du bouton.
            if let later { later.tap() } else { app.coordinate(withNormalizedOffset: CGVector(dx: 0.316, dy: 0.626)).tap() }
            _ = app.staticTexts["___"].waitForExistence(timeout: 1)
        }
    }

    private var level: XCUIElement { app.staticTexts.matching(NSPredicate(format: "label BEGINSWITH 'Niveau '")).firstMatch }

    private var secret: XCUIElement { app.secureTextFields["Mot de passe"] }

    func testRegisterPlayAndComeBack() {
        continueAfterFailure = false
        // Ce que voit une vraie personne au moment de choisir son mot de passe.
        launch()
        type("a", in: secret, "champ mot de passe")
        _ = app.staticTexts["___"].waitForExistence(timeout: 3)
        shot("00-mot-de-passe-propose")
        secret.typeText("bcdef")
        print("Saisie avec suggestion : « \(secret.value ?? "") », 6 caractères attendus")
        shot("00-mot-de-passe-suite")
        app.terminate()

        launch("-noPasswordSuggestion", "YES")
        let name = "Pomme\(Int.random(in: 100_000...999_999))"
        type("\(name)@example.test", in: app.textFields["Adresse e-mail"], "champ e-mail")
        shot("01-inscription")
        type(name, in: app.textFields["Pseudo"], "champ pseudo")
        type("un secret assez long", in: secret, "champ mot de passe")
        print("Saisie sans suggestion : « \(secret.value ?? "") », 20 caractères attendus")
        shot("01-inscription-remplie")
        secret.typeText("\n")
        expect(level, "accueil après inscription", timeout: 20)
        shot("02-accueil")

        // La fenêtre s'ouvre à un moment variable : on l'attend ici, avant qu'elle ne couvre un bouton utile.
        _ = app.buttons["Not Now"].waitForExistence(timeout: 8)
        closePasswordPrompt(over: app.buttons["Jouer"])
        app.buttons["Jouer"].tap()
        playDailyChallenge()
        app.buttons["Retour à l'accueil"].tap()
        expect(level, "accueil après la partie")
        shot("06-accueil-apres-partie")

        for (tab, file) in [("Duels", "07-duels"), ("Classement", "08-classement"), ("Profil", "09-profil")] {
            expect(app.tabBars.buttons[tab], "onglet \(tab)")
            app.tabBars.buttons[tab].tap()
            _ = app.staticTexts["___"].waitForExistence(timeout: 2) // laisse arriver les données
            shot(file)
        }

        // La session vient du trousseau : aucun écran de connexion au redémarrage.
        app.terminate()
        launch("-theme", "dark")
        expect(level, "session gardée après redémarrage")
        shot("10-accueil-sombre")
        app.terminate()
        launch("-UIPreferredContentSizeCategoryName", "UICTContentSizeCategoryAccessibilityL")
        expect(level, "accueil en grand texte")
        shot("11-accueil-grand-texte")

        // En dernier : si le duel échoue, toutes les autres captures existent déjà.
        guard ProcessInfo.processInfo.environment["KIZUNA_ROBOT"] != nil else { return }
        app.terminate()
        launch()
        expect(app.tabBars.buttons["Duels"], "onglet Duels avant le duel")
        app.tabBars.buttons["Duels"].tap()
        playDuel()
    }

    /// Duel amical complet, en temps réel, contre scripts/robot.mjs.
    private func playDuel() {
        let casual = app.buttons.matching(NSPredicate(format: "label BEGINSWITH 'Duel amical'")).firstMatch
        expect(casual, "bouton Duel amical")
        casual.tap()
        let rematch = app.buttons["Revanche"]
        // Le face-à-face ne dure que trois secondes : le manquer n'est pas une erreur.
        if app.staticTexts["Préparez-vous"].waitForExistence(timeout: 40) { shot("12-duel-face-a-face") }
        for round in 1...7 where !rematch.exists {
            expect(app.staticTexts["Manche \(round) sur 7"], "manche \(round)", timeout: 40)
            let option = app.scrollViews.buttons.allElementsBoundByIndex.first { $0.label != "Déclarer forfait" }
            if let option, option.isEnabled { option.tap() }
            guard round == 1 else { continue }
            shot("13-duel-reponse")
            if app.buttons.matching(NSPredicate(format: "label CONTAINS 'Bonne réponse'")).firstMatch.waitForExistence(timeout: 14) { shot("14-duel-correction") }
        }
        expect(rematch, "fin du duel", timeout: 40)
        _ = app.staticTexts["___"].waitForExistence(timeout: 1)
        shot("15-duel-resultat")
        app.buttons["Fermer"].tap()
        _ = app.staticTexts["___"].waitForExistence(timeout: 2)
        shot("16-duels-historique")
    }

    private func playDailyChallenge() {
        let skip = app.buttons["Passer"], next = app.buttons["Question suivante"], result = app.buttons["Voir le résultat"]
        for number in 1...20 {
            expect(skip, "question \(number)")
            if number <= 4 { shot("03-question-\(number)") }
            if number == 1 {
                _ = app.staticTexts["___"].waitForExistence(timeout: 4)
                closePasswordPrompt(over: skip)
                answer()
            }
            // Une réponse envoyée ferme la question ; sinon on passe.
            if !next.waitForExistence(timeout: number == 1 ? 4 : 0), skip.exists { skip.tap() }
            let closed = NSPredicate { _, _ in next.exists || result.exists }
            guard XCTWaiter().wait(for: [XCTNSPredicateExpectation(predicate: closed, object: nil)], timeout: 15) == .completed else {
                shot("echec-correction-\(number)")
                return XCTFail("Pas de correction à la question \(number)")
            }
            if number <= 2 { shot("04-correction-\(number)") }
            if result.exists {
                result.tap()
                expect(app.staticTexts["Précision"], "résultat de la partie")
                return shot("05-resultat")
            }
            next.tap()
        }
        XCTFail("La partie ne se termine pas")
    }

    /// Touche la première proposition. Pour un classement ou une association, cela ne suffit pas à répondre.
    private func answer() {
        let others = ["Fermer", "Passer", "Valider", "Recommencer"]
        let option = app.scrollViews.buttons.allElementsBoundByIndex.first { !others.contains($0.label) && !$0.label.hasPrefix("Indice") }
        option?.tap()
    }
}
