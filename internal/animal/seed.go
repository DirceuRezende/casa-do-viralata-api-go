package animal

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// Seed popula o catálogo inicial (só em dev) quando a tabela animals está vazia.
func Seed(ctx context.Context, s *Store, now time.Time) error {
	n, err := s.Count(ctx)
	if err != nil || n > 0 {
		return err
	}
	for _, a := range seedAnimals() {
		a.ID, a.CreatedAt, a.UpdatedAt = uuid.New(), now, now
		a.Status = Available
		for i := range a.Photos {
			a.Photos[i].ID = uuid.New()
		}
		if err := s.Save(ctx, &a); err != nil {
			return err
		}
	}
	return nil
}

func date(s string) Date {
	t, err := time.Parse(time.DateOnly, s)
	if err != nil {
		panic(err)
	}
	return Date{t}
}

func photo(url, alt string) []Photo { return []Photo{{URL: url, Alt: alt}} }

func seedAnimals() []Animal {
	return []Animal{
		{Slug: "pipoca", Name: "Pipoca", Species: Dog, Size: Medium, AgeGroup: Adult, AgeLabel: "2 anos", Sex: Female,
			WeightKg: 14.0, Neutered: true, Vaccinated: true, Dewormed: true, GoodWithKids: true, GoodWithPets: true,
			Temperament: []string{"Carinhosa", "Companheira", "Adora passear"},
			ShortBio:    "Vira-lata caramelo dócil, já anda super bem na guia e ama cochilar perto de gente.",
			Story:       "Pipoca foi resgatada nos arredores de Guarulhos quando buscava abrigo perto de uma padaria. Chegou magrinha e tímida, mas em poucas semanas mostrou o coração gigante que tem. Hoje é a primeira a abanar o rabo quando a equipe chega ao abrigo, se dá bem com outros cães e adora passeios tranquilos no fim da tarde.",
			Location:    "Guarulhos, SP", Featured: true,
			Photos:    photo("/images/pets/pipoca.jpg", "Pipoca, cadela vira-lata caramelo de porte médio sentada na grama sob luz suave da tarde"),
			RescuedAt: date("2026-06-14")},
		{Slug: "pacoca", Name: "Paçoca", Species: Dog, Size: Medium, AgeGroup: Puppy, AgeLabel: "6 meses", Sex: Male,
			WeightKg: 8.5, Neutered: true, Vaccinated: true, Dewormed: true, GoodWithKids: true, GoodWithPets: true,
			Temperament: []string{"Brincalhão", "Curioso", "Aprende rápido"},
			ShortBio:    "Filhotão orelhudo cheio de energia boa, ideal para famílias que gostam de brincar.",
			Story:       "Paçoca e seus irmãos foram encontrados em uma caixa próxima à estrada em Ferraz de Vasconcelos. Ele cresceu forte no abrigo, tomou todas as doses da vacina e já foi castrado. É muito curioso, aprende comandos básicos com petisco e transforma qualquer quintal em festa.",
			Location:    "Ferraz de Vasconcelos, SP", Featured: true,
			Photos:    photo("/images/pets/pacoca.jpg", "Paçoca, filhote macho de pelagem bege clara com orelhas grandes olhando curioso em um pátio ensolarado"),
			RescuedAt: date("2026-08-20")},
		{Slug: "guto", Name: "Guto", Species: Cat, Size: Small, AgeGroup: Adult, AgeLabel: "3 anos", Sex: Male,
			WeightKg: 4.6, Neutered: true, Vaccinated: true, Dewormed: true, GoodWithKids: true, GoodWithPets: true,
			Temperament: []string{"Calmo", "Ronronador", "Caseiro"},
			ShortBio:    "Gato frajola tranquilo que adora sol na janela, sachê no fim do dia e colo sem pressa.",
			Story:       "Guto viveu meses em um estacionamento até uma moradora pedir ajuda à Casa do Vira-Lata. Testado negativo para FIV e FeLV, ele se adaptou rápido à vida dentro de casa, usa a caixa de areia direitinho e é o companheiro perfeito para quem trabalha em home office.",
			Location:    "Guarulhos, SP", Featured: true,
			Photos:    photo("/images/pets/guto.jpg", "Guto, gato frajola preto e branco de olhos esverdeados descansando em um banco de madeira ao sol"),
			RescuedAt: date("2026-05-02")},
		{Slug: "amora", Name: "Amora", Species: Dog, Size: Medium, AgeGroup: Senior, AgeLabel: "8 anos", Sex: Female,
			WeightKg: 16.0, Neutered: true, Vaccinated: true, Dewormed: true, GoodWithKids: true, GoodWithPets: true,
			Temperament: []string{"Serena", "Grata", "Companheira de sofá"},
			ShortBio:    "Senhorinha rajada de olhar manso que só quer uma caminha macia e passeios curtos.",
			Story:       "Amora passou anos nas ruas até chegar ao abrigo com cansaço extremo e dermatite já completamente tratada. Aos 8 anos, está com exames em dia e tem a doçura típica de quem sabe valorizar cada carinho. Ideal para apartamentos tranquilos ou casas com rotina serena.",
			Location:    "Guarulhos, SP", Featured: true,
			Photos:    photo("/images/pets/amora.jpg", "Amora, cadela idosa rajada com focinho levemente grisalho descansando em uma almofada na varanda"),
			RescuedAt: date("2026-03-11")},
		{Slug: "neguinho", Name: "Neguinho", Species: Dog, Size: Medium, AgeGroup: Adult, AgeLabel: "4 anos", Sex: Male,
			WeightKg: 17.0, Neutered: true, Vaccinated: true, Dewormed: true, GoodWithKids: true, GoodWithPets: true,
			Temperament: []string{"Alegre", "Leal", "Sociável"},
			ShortBio:    "Pretinho de gravatinha branca no peito, sorriso aberto e paixão por bolinhas.",
			Story:       "Cães pretos costumam esperar mais tempo para serem notados nas feirinhas, mas quem conhece o Neguinho se apaixona na hora. Resgatado após um atropelamento leve do qual se recuperou 100%, ele esbanja saúde, obediência e alegria.",
			Location:    "Ferraz de Vasconcelos, SP",
			Photos:      photo("/images/pets/neguinho.jpg", "Neguinho, cachorro macho adulto preto com pequena mancha branca no peito sorrindo no gramado"),
			RescuedAt:   date("2026-04-18")},
		{Slug: "tangerina", Name: "Tangerina", Species: Cat, Size: Small, AgeGroup: Adult, AgeLabel: "1 ano e 6 meses", Sex: Female,
			WeightKg: 3.8, Neutered: true, Vaccinated: true, Dewormed: true, GoodWithKids: true, GoodWithPets: false,
			Temperament: []string{"Afetuosa", "Conversadeira", "Curiosa"},
			ShortBio:    "Gatinha laranja super falante que adora acompanhar cada passo pela casa.",
			Story:       "Tangerina foi resgatada ainda jovem de um telhado onde ficou presa na chuva. Hoje está castrada, vacinada e pronta para ser a rainha da casa — ela prefere ser filha única felina para receber toda a atenção da família.",
			Location:    "Guarulhos, SP",
			Photos:      photo("/images/pets/tangerina.jpg", "Tangerina, gata laranja tigrada jovem enrolada confortavelmente em uma manta bege à luz da janela"),
			RescuedAt:   date("2026-07-09")},
		{Slug: "thor", Name: "Thor", Species: Dog, Size: Large, AgeGroup: Adult, AgeLabel: "3 anos", Sex: Male,
			WeightKg: 26.0, Neutered: true, Vaccinated: true, Dewormed: true, GoodWithKids: true, GoodWithPets: true,
			Temperament: []string{"Atlético", "Protetor gentil", "Brincalhão"},
			ShortBio:    "Grandão manchado que se acha filhote de colo e ama caminhadas longas no parque.",
			Story:       "Thor chegou ao abrigo depois que sua antiga família se mudou e o deixou para trás. Apesar do susto, manteve a confiança nas pessoas. Adora correr atrás de corda, é muito educado e combina muito com tutores ativos ou casas com quintal seguro.",
			Location:    "Ferraz de Vasconcelos, SP",
			Photos:      photo("/images/pets/thor.jpg", "Thor, cachorro vira-lata de porte grande branco com manchas marrons sorrindo em um quintal ensolarado"),
			RescuedAt:   date("2026-05-29")},
		{Slug: "belinha", Name: "Belinha", Species: Dog, Size: Small, AgeGroup: Adult, AgeLabel: "3 anos", Sex: Female,
			WeightKg: 7.2, Neutered: true, Vaccinated: true, Dewormed: true, GoodWithKids: true, GoodWithPets: true,
			Temperament: []string{"Meiga", "Espertinha", "Ótima para apartamento"},
			ShortBio:    "Clássica \"fiapo de manga\" de porte pequeno, pelagem creme e coração grudado no tutor.",
			Story:       "Belinha foi encontrada vagando perto de um terminal de ônibus em Guarulhos, cheia de nós no pelo. Depois de um banho caprichado, vacinas e castração, revelou-se uma companheira leve, silenciosa e super adaptável a apartamentos.",
			Location:    "Guarulhos, SP",
			Photos:      photo("/images/pets/belinha.jpg", "Belinha, cadela pequena de pelo creme arrepiado estilo fiapo de manga sentada em degrau ensolarado"),
			RescuedAt:   date("2026-08-03")},
		{Slug: "mel", Name: "Mel", Species: Cat, Size: Small, AgeGroup: Senior, AgeLabel: "7 anos", Sex: Female,
			WeightKg: 4.1, Neutered: true, Vaccinated: true, Dewormed: true, GoodWithKids: false, GoodWithPets: true,
			Temperament: []string{"Delicada", "Observadora", "Carinhosa no tempo dela"},
			ShortBio:    "Gatinha tricolor tranquila, adora cantinhos silenciosos e cochilos perto de plantas seguras.",
			Story:       "Mel perdeu sua tutora idosa e chegou à Casa do Vira-Lata bastante assustada. Com paciência e respeito ao seu ritmo, voltou a pedir cafuné atrás das orelhas. Procura um lar calmo, com janelas teladas e gente paciente.",
			Location:    "Guarulhos, SP",
			Photos:      photo("/images/pets/mel.jpg", "Mel, gata tricolor branca, laranja e preta descansando perto de vasos de plantas em uma janela iluminada"),
			RescuedAt:   date("2026-06-27")},
		{Slug: "chico", Name: "Chico", Species: Cat, Size: Small, AgeGroup: Puppy, AgeLabel: "5 meses", Sex: Male,
			WeightKg: 2.4, Neutered: false, Vaccinated: true, Dewormed: true, GoodWithKids: true, GoodWithPets: true,
			Temperament: []string{"Sapeca", "Sociável", "Dorme no colo"},
			ShortBio:    "Filhotinho tigrado cinza com bigodes atentos e bateria infinita para bolinhas de papel.",
			Story:       "Chico foi resgatado de um bueiro ainda recém-nascido e alimentado na mamadeira por uma voluntária da ONG. Hoje come ração seca, é super sociável com outros gatos e tem castração garantida pela ONG ao completar 6 meses.",
			Location:    "Ferraz de Vasconcelos, SP",
			Photos:      photo("/images/pets/chico.jpg", "Chico, filhote de gato tigrado cinza com olhos grandes e curiosos sobre um tapete de palha natural"),
			RescuedAt:   date("2026-09-12")},
	}
}
