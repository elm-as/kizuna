import Authentication
import Battles
import Core
import DesignSystem
import Home
import Networking
import Profile
import Quiz
import Rankings
import SwiftUI

@main
struct KizunaApp: App {
    @State private var signedIn: Bool?
    @AppStorage("theme") private var theme = "system"
    private let api: APIClient

    init() {
        guard let text = Bundle.main.object(forInfoDictionaryKey: "KizunaAPIURL") as? String, let url = URL(string: text) else { fatalError("KizunaAPIURL absent d'Info.plist") }
        api = APIClient(base: url, store: KeychainTokenStore(), deviceName: UIDevice.current.model, cacheDirectory: FileManager.default.urls(for: .cachesDirectory, in: .userDomainMask).first)
    }

    var body: some Scene {
        WindowGroup {
            Group {
                switch signedIn {
                case nil: Palette.paper.ignoresSafeArea()
                case false?: AuthView(service: api)
                case true?: MainView(api: api, theme: $theme)
                }
            }
            .tint(Palette.ink)
            .preferredColorScheme(theme == "dark" ? .dark : theme == "light" ? .light : nil)
            .task { for await value in api.signedIn { signedIn = value } }
        }
    }
}

struct MainView: View {
    private enum Tab: Hashable { case home, duels, ranking, profile }
    let api: APIClient
    @Binding var theme: String
    @State private var tab = Tab.home
    @State private var game: QuizEntry?
    @State private var challenge: String?
    @State private var refresh = 0

    var body: some View {
        TabView(selection: $tab) {
            HomeView(
                service: api, refreshKey: refresh,
                onMode: { game = .mode($0.code, challenge: !$0.challenge.isEmpty) },
                onResume: { game = .resume($0) }, onDuels: { tab = .duels }, onRanking: { tab = .ranking }
            )
            .tabItem { Label(L("tab_home"), systemImage: "house") }.tag(Tab.home)
            DuelView(service: api, challenge: $challenge).tabItem { Label(L("tab_duels"), systemImage: "figure.fencing") }.tag(Tab.duels)
            RankingView(service: api).tabItem { Label(L("tab_ranking"), systemImage: "chart.bar") }.tag(Tab.ranking)
            ProfileView(service: api, auth: api, theme: $theme) { challenge = $0; tab = .duels }.tabItem { Label(L("tab_profile"), systemImage: "person") }.tag(Tab.profile)
        }
        .fullScreenCover(item: $game, onDismiss: { refresh += 1 }) { entry in QuizView(service: api, entry: entry) { game = nil } }
        .onChange(of: tab) { _, now in if now == .home { refresh += 1 } }
    }
}
