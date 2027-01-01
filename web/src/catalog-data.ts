// One provider per line:
// id|name|country|site|services|server locations|pros|cons|English|Spanish
// The summaries and tags are Kumo's own review from public information, not the
// result of buying each service. Prices are never written here.
export const REVIEWED = '2026-12-31';
export const providerLines = `
aws|Amazon Web Services|US|aws.amazon.com|cloud vps storage domains|US CA MX BR IE GB DE FR IT ES SE CH ZA BH AE IL IN JP KR SG ID MY TH AU NZ|api global managed scale arm|complex egress|The widest catalogue of cloud services. Lightsail is its simple, fixed-price option; the rest needs time to learn and to keep the bill under control.|El catálogo de nube más amplio. Lightsail es su opción simple de precio fijo; el resto exige tiempo para aprenderlo y para controlar la factura.
azure|Microsoft Azure|US|azure.microsoft.com|cloud storage|US CA MX BR IE GB DE FR IT ES SE NO CH PL ZA AE QA IL IN JP KR SG ID MY AU NZ|api global managed scale|complex egress|Natural choice for companies that already use Microsoft products. Plenty of regions and identity tools; dense console and prices.|Opción natural para empresas que ya usan productos de Microsoft. Muchas regiones y herramientas de identidad; consola y precios densos.
gcp|Google Cloud|US|cloud.google.com|cloud storage|US CA MX BR CL IE GB DE FR IT ES FI NL BE CH PL ZA QA SA IL IN JP KR TW HK SG ID AU|api global managed scale free|complex egress|Strong in data, Kubernetes and network. Includes a very small free machine in some US regions.|Fuerte en datos, Kubernetes y red. Incluye una máquina gratuita muy pequeña en algunas regiones de EE. UU.
oracle|Oracle Cloud|US|www.oracle.com/cloud|cloud storage|US CA MX BR CL CO GB DE FR IT ES NL SE CH ZA AE SA IL IN JP KR SG AU|api global managed free arm traffic|complex reclaim stock|Its permanent free tier is the most generous for one small server, but the terms changed in 2026 and free machines can be reclaimed.|Su capa gratuita permanente es la más generosa para un servidor chico, pero las condiciones cambiaron en 2026 y las máquinas gratuitas pueden ser recuperadas.
ibm|IBM Cloud|US|www.ibm.com/cloud|cloud dedicated storage|US CA BR GB DE ES JP IN AU|api managed scale|complex egress|Aimed at large companies, with dedicated servers and support contracts.|Orientado a grandes empresas, con servidores dedicados y contratos de soporte.
digitalocean|DigitalOcean|US|www.digitalocean.com|vps cloud storage paas|US CA GB DE NL IN SG AU|api simple managed global hourly|usd|Clear panel, very good documentation and flat prices. It costs more per GB of memory than budget hosts.|Panel claro, documentación muy buena y precios planos. Cuesta más por GB de memoria que los proveedores económicos.
linode|Akamai (Linode)|US|www.linode.com|vps cloud storage|US CA BR GB DE FR IT ES NL SE IN JP SG ID AU|api simple managed global hourly traffic|usd|Veteran VPS company, now part of Akamai. Simple, with included traffic and one of the few with a public price list.|Empresa veterana de VPS, ahora parte de Akamai. Simple, con tráfico incluido y una de las pocas con lista de precios pública.
vultr|Vultr|US|www.vultr.com|vps cloud dedicated storage|US CA MX BR CL GB DE FR ES NL SE PL ZA IL IN JP KR SG AU|api simple global hourly ddos|usd|Many locations, São Paulo and Santiago among them. Good for being close to users in several countries.|Muchas ubicaciones, entre ellas San Pablo y Santiago. Buena para estar cerca de usuarios en varios países.
cloudflare|Cloudflare|US|www.cloudflare.com|domains storage paas|global|api atcost privacy ddos free global|noservers|Registers domains at cost and adds DNS and protection for free. The domain must use its DNS, and it does not rent servers.|Registra dominios al costo y suma DNS y protección gratis. El dominio debe usar su DNS y no alquila servidores.
porkbun|Porkbun|US|porkbun.com|domains web|US|api privacy simple|noservers|Low, clear prices, with renewal shown next to registration. Publishes its whole price list, which Kumo can read.|Precios bajos y claros, con la renovación al lado del registro. Publica toda su lista de precios, que Kumo puede leer.
namecheap|Namecheap|US|www.namecheap.com|domains web vps|US GB SG|privacy simple|renewal|Popular registrar with free privacy. Compare the renewal price, often higher than the first year.|Registrador popular con privacidad gratis. Compara el precio de renovación, muchas veces mayor que el primer año.
namesilo|NameSilo|US|www.namesilo.com|domains|US|api privacy lowcost|noservers|Plain registrar with stable prices and discounts for many domains.|Registrador sencillo con precios estables y descuentos por cantidad.
dynadot|Dynadot|US|www.dynadot.com|domains|US|api privacy|noservers|Registrar with many extensions and tools for people who manage many domains.|Registrador con muchas extensiones y herramientas para quien administra muchos dominios.
godaddy|GoDaddy|US|www.godaddy.com|domains web vps|US GB SG|localsupport simple|renewal|The largest registrar, with support in many countries. First-year offers and add-ons make the real cost harder to see.|El registrador más grande, con soporte en muchos países. Las ofertas del primer año y los adicionales hacen más difícil ver el costo real.
squarespace|Squarespace Domains|US|domains.squarespace.com|domains web|US|privacy simple|noservers|Took over Google Domains. Comfortable if you also build the site there.|Se quedó con Google Domains. Cómodo si también armas el sitio ahí.
racknerd|RackNerd|US|www.racknerd.com|vps dedicated web|US CA GB FR NL IE|lowcost|support commitment|Known for very cheap yearly VPS offers. Best for projects that tolerate modest support.|Conocido por ofertas anuales de VPS muy baratas. Mejor para proyectos que toleran un soporte modesto.
interserver|InterServer|US|www.interserver.net|vps dedicated web|US|lowcost simple|fewregions|Sells servers in small slices with a price that does not rise on renewal, according to the company. Only in the US.|Vende servidores en porciones con un precio que, según la empresa, no sube al renovar. Solo en EE. UU.
dreamhost|DreamHost|US|www.dreamhost.com|web vps domains|US|simple privacy|renewal fewregions|Long-running host, focused on WordPress and shared hosting.|Hosting de larga trayectoria, enfocado en WordPress y alojamiento compartido.
liquidweb|Liquid Web|US|www.liquidweb.com|dedicated vps cloud|US NL|managed|expensive|Managed servers with staff that administers them. Pays off when you do not want to do it yourself.|Servidores administrados por su personal. Conviene cuando no quieres hacerlo tú.
hostwinds|Hostwinds|US|www.hostwinds.com|vps dedicated web|US NL|hourly simple|fewregions|Hourly VPS and shared hosting in a few locations.|VPS por hora y alojamiento compartido en pocas ubicaciones.
flyio|Fly.io|US|fly.io|paas|US CA BR GB DE FR NL SE IN JP SG ZA AU|api global|complex usd|Runs containers near users in many cities. It is a platform: Kumo cannot manage it over SSH.|Ejecuta contenedores cerca de los usuarios en muchas ciudades. Es una plataforma: Kumo no puede administrarla por SSH.
render|Render|US|render.com|paas|US DE SG|simple managed|usd|Publishes applications from Git without managing servers. More expensive than a VPS as it grows.|Publica aplicaciones desde Git sin administrar servidores. Más caro que un VPS a medida que crece.
railway|Railway|US|railway.com|paas|US NL SG|simple managed|usd|Quick way to publish projects and databases, billed by use.|Forma rápida de publicar proyectos y bases, con cobro por uso.
whc|Web Hosting Canada|CA|whc.ca|web vps domains|CA|local localpay localsupport|fewregions|Canadian host with servers and support in the country, in English and French.|Hosting canadiense con servidores y soporte en el país, en inglés y francés.
neubox|Neubox|MX|neubox.com|web domains vps|MX US|localpay localsupport|renewal|Mexican host with billing in pesos and support in Spanish.|Hosting mexicano con cobro en pesos y soporte en español.
akky|Akky|MX|www.akky.mx|domains web|MX|localpay localsupport|noservers|Registrar linked to the .mx registry.|Registrador vinculado al registro de .mx.
donweb|DonWeb|AR|donweb.com|vps cloud dedicated web domains|AR|local localpay localsupport|renewal fewregions|Argentine company with its own data centres in Rosario. You choose memory, CPU and disk separately and pay in pesos. Watch the renewal price of the offers.|Empresa argentina con datacenters propios en Rosario. Eliges memoria, CPU y disco por separado y pagas en pesos. Cuidado con el precio de renovación de las ofertas.
baehost|BAEHOST|AR|baehost.com|vps dedicated web domains|AR US|local localpay localsupport|fewregions|Argentine host aimed at companies, with virtual servers and support in Spanish.|Hosting argentino orientado a empresas, con servidores virtuales y soporte en español.
neolo|Neolo|AR|www.neolo.com|web vps domains|US GB|localpay localsupport|fewregions|Argentine host with prices in pesos. Its VPS are in the US, UK or Europe, not in Argentina.|Hosting argentino con precios en pesos. Sus VPS están en EE. UU., Reino Unido o Europa, no en Argentina.
nicar|NIC Argentina|AR|nic.ar|domains|AR|local localpay localsupport|id noservers|The official registry of .ar: the only place to register .com.ar and .ar. Needs a tax ID (CUIT/CUIL) and a level of official identity.|El registro oficial de .ar: el único lugar para registrar .com.ar y .ar. Pide CUIT o CUIL y clave fiscal.
locaweb|Locaweb|BR|www.locaweb.com.br|web vps cloud domains|BR|local localpay localsupport|language renewal|One of the largest Brazilian hosts. Local payment and support in Portuguese.|Uno de los hostings brasileños más grandes. Pago local y soporte en portugués.
magalu|Magalu Cloud|BR|magalu.cloud|cloud storage|BR|local localpay api sovereignty|language|Brazilian public cloud with prices in reais, an alternative to paying foreign clouds in dollars.|Nube pública brasileña con precios en reales, alternativa a pagar nubes extranjeras en dólares.
kinghost|KingHost|BR|king.host|web vps domains|BR|local localpay localsupport|language|Brazilian host for small and medium companies.|Hosting brasileño para pymes.
registrobr|Registro.br|BR|registro.br|domains|BR|local localpay|id noservers|Official registry of .br. Needs a Brazilian CPF or CNPJ.|Registro oficial de .br. Pide CPF o CNPJ brasileño.
nicchile|NIC Chile|CL|www.nic.cl|domains|CL|local localpay|noservers|Official registry of .cl, with direct sale.|Registro oficial de .cl, con venta directa.
colombiahosting|Colombia Hosting|CO|www.colombiahosting.com.co|web vps domains|CO US|localpay localsupport|fewregions|Colombian host with local billing and support.|Hosting colombiano con facturación y soporte local.
antel|Antel|UY|www.antel.com.uy|cloud web domains|UY|local localpay localsupport sovereignty|fewregions|State telecom company of Uruguay, with its own data centre.|Empresa estatal de telecomunicaciones de Uruguay, con datacenter propio.
puntope|punto.pe|PE|punto.pe|domains|PE|local|noservers|Official registry of .pe.|Registro oficial de .pe.
hetzner|Hetzner|DE|www.hetzner.com|cloud vps dedicated storage domains web|DE FI US SG|lowcost api hourly traffic arm dedicated|hikes stock id|Reference for price and performance in Europe. In 2026 it raised prices and its cheapest plans were often out of stock.|Referencia de precio y rendimiento en Europa. En 2026 subió los precios y sus planes más baratos estuvieron muchas veces agotados.
contabo|Contabo|DE|contabo.com|vps dedicated storage|DE FR GB US SG JP IN AU|lowcost traffic global|support|A lot of memory and disk for the price. Performance varies more than in premium hosts because resources are shared by many customers.|Mucha memoria y disco por el precio. El rendimiento varía más que en proveedores premium porque los recursos se comparten entre muchos clientes.
netcup|netcup|DE|www.netcup.com|vps dedicated web domains|DE AT NL US|lowcost traffic arm|commitment|Good value German servers. Read the minimum contract term before ordering.|Servidores alemanes de buena relación precio-calidad. Lee la permanencia mínima antes de contratar.
ionos|IONOS|DE|www.ionos.com|vps cloud dedicated web domains|DE GB FR ES US|lowcost localsupport simple|renewal|Large European host with cheap entry plans and phone support. Check what it costs after the first period.|Hosting europeo grande con planes de entrada baratos y atención telefónica. Revisa cuánto cuesta después del primer período.
strato|STRATO|DE|www.strato.de|web vps dedicated domains|DE|lowcost local localsupport|language renewal|German host from the same group as IONOS, mostly for customers in Germany.|Hosting alemán del mismo grupo que IONOS, sobre todo para clientes de Alemania.
stackit|STACKIT|DE|www.stackit.de|cloud storage|DE AT|sovereignty api managed|complex|Cloud of the Schwarz group (Lidl), aimed at companies that need data in Germany or Austria.|Nube del grupo Schwarz (Lidl), para empresas que necesitan los datos en Alemania o Austria.
ovh|OVHcloud|FR|www.ovhcloud.com|vps cloud dedicated web domains storage|FR DE GB PL CA US SG AU IN|lowcost traffic ddos api dedicated global|support|The largest European host. Everything from cheap VPS to dedicated servers, with protection against attacks included.|El hosting europeo más grande. Desde VPS baratos hasta dedicados, con protección contra ataques incluida.
scaleway|Scaleway|FR|www.scaleway.com|cloud dedicated storage paas|FR NL PL|api managed hourly sovereignty|fewregions|French cloud with managed services and European jurisdiction.|Nube francesa con servicios administrados y jurisdicción europea.
gandi|Gandi|FR|www.gandi.net|domains web|FR|api privacy|expensive noservers|Veteran registrar with many extensions. Its prices rose noticeably after it changed owners.|Registrador veterano con muchas extensiones. Sus precios subieron bastante después de cambiar de dueño.
o2switch|o2switch|FR|www.o2switch.fr|web domains|FR|local localsupport simple|language noservers|French shared hosting with a single plan.|Alojamiento compartido francés con un solo plan.
infomaniak|Infomaniak|CH|www.infomaniak.com|web cloud vps domains storage|CH|green local sovereignty managed|fewregions|Swiss company owned by its founders and staff, with its own data centres and a strong stance on privacy and energy.|Empresa suiza de sus fundadores y empleados, con datacenters propios y una postura firme en privacidad y energía.
exoscale|Exoscale|CH|www.exoscale.com|cloud storage|CH AT DE BG|api sovereignty managed hourly|expensive|European cloud for technical teams, with data in Switzerland and nearby countries.|Nube europea para equipos técnicos, con datos en Suiza y países cercanos.
upcloud|UpCloud|FI|upcloud.com|cloud vps storage|FI DE NL GB ES SE PL US SG AU|api hourly simple global|expensive|Finnish cloud known for fast disks and simple prices.|Nube finlandesa conocida por discos rápidos y precios simples.
zoner|Zoner|FI|www.zoner.fi|web vps domains|FI|local localsupport|language|Finnish host with local support.|Hosting finlandés con soporte local.
hostinger|Hostinger|LT|www.hostinger.com|web vps domains|LT FR GB DE US BR IN ID MY SG|lowcost simple localsupport localpay|renewal commitment|Very easy to start and sold in many currencies. The advertised price needs a long prepayment and rises when it renews.|Muy fácil para empezar y se vende en muchas monedas. El precio anunciado exige pagar mucho tiempo por adelantado y sube al renovar.
cherry|Cherry Servers|LT|www.cherryservers.com|dedicated vps cloud|LT NL DE SE US SG|api hourly dedicated|fewregions|Dedicated servers by the hour with automation.|Servidores dedicados por hora con automatización.
time4vps|Time4VPS|LT|www.time4vps.com|vps|LT|lowcost|fewregions commitment|Economical Lithuanian VPS, cheaper when paid for long periods.|VPS lituanos económicos, más baratos al pagar períodos largos.
bacloud|BaCloud|LT|www.bacloud.com|vps dedicated|LT NL GB US|lowcost dedicated|support|Budget virtual and dedicated servers.|Servidores virtuales y dedicados económicos.
deac|DEAC|LV|www.deac.eu|cloud dedicated|LV|local dedicated|expensive|Data centre operator in Riga, for companies.|Operador de datacenter en Riga, para empresas.
zone|Zone|EE|www.zone.eu|web vps domains|EE|local localsupport simple|fewregions|The best-known Estonian host and registrar.|El hosting y registrador estonio más conocido.
aruba|Aruba|IT|www.aruba.it|web vps cloud dedicated domains|IT CZ PL|local localsupport localpay green|language|The largest Italian host, with its own data centres.|El hosting italiano más grande, con datacenters propios.
seeweb|Seeweb|IT|www.seeweb.it|cloud vps dedicated web|IT CH BG|local green sovereignty|fewregions|Italian cloud with local support and sustainability commitments.|Nube italiana con soporte local y compromisos de sustentabilidad.
arsys|Arsys|ES|www.arsys.es|web vps cloud dedicated domains|ES|local localsupport|renewal|Veteran Spanish host, part of the IONOS group.|Hosting español veterano, parte del grupo IONOS.
clouding|Clouding.io|ES|clouding.io|vps cloud|ES|local hourly simple localsupport|fewregions|Spanish cloud servers by the hour in Barcelona, with support in Spanish.|Servidores en la nube por hora en Barcelona, con soporte en español.
dinahosting|dinahosting|ES|dinahosting.com|web vps domains dedicated|ES|local localsupport api|fewregions|Galician host and registrar with good reputation for support in Spanish.|Hosting y registrador gallego con buena fama por su soporte en español.
dondominio|DonDominio|ES|www.dondominio.com|domains web|ES|api localsupport privacy|noservers|Spanish registrar with many extensions and support in Spanish.|Registrador español con muchas extensiones y soporte en español.
raiola|Raiola Networks|ES|raiolanetworks.com|web vps domains|ES|local localsupport|fewregions|Spanish host focused on WordPress.|Hosting español enfocado en WordPress.
ptisp|PTisp|PT|ptisp.pt|web vps cloud domains|PT|local localsupport localpay|language|Portuguese host with servers in the country.|Hosting portugués con servidores en el país.
transip|TransIP|NL|www.transip.nl|vps web domains storage|NL|local api localsupport|language fewregions|Dutch VPS and domain company with a well-made panel.|Empresa neerlandesa de VPS y dominios con un panel bien hecho.
leaseweb|Leaseweb|NL|www.leaseweb.com|dedicated cloud vps|NL DE GB US CA SG HK JP AU|global dedicated traffic api|complex|Large supplier of dedicated servers and traffic.|Gran proveedor de servidores dedicados y tráfico.
combell|Combell|BE|www.combell.com|web vps domains|BE|local localsupport|expensive|Belgian host with support in Dutch, French and English.|Hosting belga con soporte en neerlandés, francés e inglés.
fasthosts|Fasthosts|GB|www.fasthosts.co.uk|web vps dedicated domains|GB|local localsupport|renewal|British host with its own data centres, in the IONOS group.|Hosting británico con datacenters propios, del grupo IONOS.
krystal|Krystal|GB|krystal.io|web cloud domains|GB|green localsupport|expensive|Independent British host with renewable energy.|Hosting británico independiente con energía renovable.
mythic|Mythic Beasts|GB|www.mythic-beasts.com|vps dedicated domains web|GB NL US|api localsupport ipv6|expensive|Small technical company, well liked by developers. Hosts Raspberry Pi servers too.|Empresa técnica chica, muy valorada por desarrolladores. También aloja servidores Raspberry Pi.
blacknight|Blacknight|IE|www.blacknight.com|web vps dedicated domains|IE|local localsupport|fewregions|Irish host and registrar with a data centre in Carlow.|Hosting y registrador irlandés con datacenter en Carlow.
glesys|GleSYS|SE|glesys.com|cloud vps dedicated|SE FI NL GB NO|api local sovereignty|expensive|Swedish cloud provider for companies, with Nordic data centres.|Proveedor de nube sueco para empresas, con datacenters nórdicos.
bahnhof|Bahnhof|SE|bahnhof.cloud|cloud dedicated|SE|sovereignty local|language|Swedish internet provider known for defending privacy.|Proveedor de internet sueco conocido por defender la privacidad.
loopia|Loopia|SE|www.loopia.com|web domains vps|SE|localsupport simple|renewal|Popular Swedish host and registrar.|Hosting y registrador sueco popular.
simply|Simply.com|DK|www.simply.com|web domains|DK|simple localsupport lowcost|noservers|Danish shared hosting and domains.|Alojamiento compartido y dominios de Dinamarca.
onecom|one.com|DK|www.one.com|web domains|DK|simple|renewal noservers|Shared hosting for beginners, sold across Europe.|Alojamiento compartido para principiantes, vendido en toda Europa.
domeneshop|Domeneshop|NO|domene.shop|domains web|NO|simple localsupport api|noservers|The best-known Norwegian registrar, with plain prices.|El registrador noruego más conocido, con precios claros.
1984|1984 Hosting|IS|1984.hosting|web vps domains|IS|green privacyfirst|fewregions|Icelandic host focused on civil rights and privacy, with renewable energy.|Hosting islandés centrado en derechos civiles y privacidad, con energía renovable.
orangewebsite|OrangeWebsite|IS|www.orangewebsite.com|web vps dedicated|IS|green privacyfirst|expensive|Icelandic host that values freedom of speech.|Hosting islandés que valora la libertad de expresión.
homepl|home.pl|PL|home.pl|web vps domains|DE|localpay localsupport|language renewal|Big Polish brand, in the IONOS group. The locations listed for its Linux VPS in 2026 were outside Poland.|Gran marca polaca, del grupo IONOS. Las ubicaciones que mostraba para sus VPS Linux en 2026 estaban fuera de Polonia.
nazwapl|nazwa.pl|PL|www.nazwa.pl|web vps dedicated domains|PL|local localpay localsupport|language renewal|Polish registrar and host with servers in Warsaw. Net prices: add 23% VAT.|Registrador y hosting polaco con servidores en Varsovia. Precios netos: suma 23 % de IVA.
cyberfolks|cyber_Folks|PL|cyberfolks.pl|web vps domains|PL|local localpay localsupport|language renewal|Large Polish group with servers in Gdansk. The offers apply to the first period only.|Gran grupo polaco con servidores en Gdansk. Las ofertas valen solo para el primer período.
mikrus|mikr.us|PL|mikr.us|vps|PL FI|lowcost simple localpay|language support|Tiny, extremely cheap servers for learning and hobbies, with an active Polish community. Not for critical services.|Servidores diminutos y baratísimos para aprender y para hobbies, con una comunidad polaca activa. No para servicios críticos.
oktawave|Oktawave|PL|oktawave.com|cloud|PL|local sovereignty hourly|language expensive|Polish cloud for companies.|Nube polaca para empresas.
wedos|WEDOS|CZ|www.wedos.com|web vps domains|CZ|local lowcost ddos localpay|language|The largest Czech host by domains, with its own data centres.|El hosting checo más grande por dominios, con datacenters propios.
forpsi|Forpsi|CZ|www.forpsi.com|web vps dedicated domains|CZ|local localpay|language|Czech host in the Aruba group, also active in Slovakia, Hungary and Poland.|Hosting checo del grupo Aruba, activo también en Eslovaquia, Hungría y Polonia.
vshosting|vshosting|CZ|vshosting.eu|dedicated cloud|CZ|managed local|expensive|Managed servers for online shops and applications.|Servidores administrados para tiendas y aplicaciones.
websupport|Websupport|SK|www.websupport.sk|web vps domains|SK|local localpay localsupport|language|The best-known Slovak host.|El hosting eslovaco más conocido.
rackforest|RackForest|HU|rackforest.com|vps cloud dedicated web domains|HU|local localpay localsupport|fewregions|Hungarian provider with its own data centre in Budapest.|Proveedor húngaro con datacenter propio en Budapest.
world4you|World4You|AT|www.world4you.com|web domains vps|AT|local localsupport|language|Austrian host with servers in the country.|Hosting austríaco con servidores en el país.
easyname|easyname|AT|www.easyname.com|web domains vps|AT|localsupport simple|language|Austrian registrar and host.|Registrador y hosting austríaco.
hostico|Hostico|RO|hostico.ro|web vps dedicated domains|RO|local localpay localsupport|language|Romanian host with local servers.|Hosting rumano con servidores locales.
superhosting|SuperHosting.BG|BG|www.superhosting.bg|web vps domains|BG|local localpay localsupport|language|The best-known Bulgarian host.|El hosting búlgaro más conocido.
siteground|SiteGround|BG|www.siteground.com|web cloud domains|US GB DE NL FR ES SG AU|managed simple localsupport|renewal|Shared hosting valued for WordPress support. The renewal price is several times the offer.|Alojamiento compartido valorado por su soporte de WordPress. La renovación cuesta varias veces la oferta.
papaki|Papaki|GR|www.papaki.com|web domains vps|GR|local localpay localsupport|language|Greek registrar and host.|Registrador y hosting griego.
neoserv|NEOSERV|SI|www.neoserv.com|web vps domains|SI|local localsupport|language|Slovenian host and registrar.|Hosting y registrador esloveno.
plushosting|Plus Hosting|HR|plus.hr|web vps domains|HR|local localsupport|language|Croatian host, active in the region.|Hosting croata, activo en la región.
alexhost|AlexHost|MD|alexhost.com|vps dedicated web domains|MD|lowcost privacyfirst|support|Moldovan host with its own data centre and permissive content rules. Check that they fit your project.|Hosting moldavo con datacenter propio y reglas de contenido permisivas. Revisa que sirvan para tu proyecto.
ukraine|Hosting Ukraine|UA|www.ukraine.com.ua|web vps domains cloud|UA|local localpay localsupport|language war|The largest Ukrainian host. Consider keeping copies outside the country because of the war.|El hosting ucraniano más grande. Conviene tener copias fuera del país por la guerra.
hostiq|HOSTiQ|UA|hostiq.ua|web vps domains dedicated|UA NL US|localpay localsupport|language|Ukrainian host that also offers servers abroad.|Hosting ucraniano que también ofrece servidores en el exterior.
gigacloud|GigaCloud|UA|gigacloud.ua|cloud|UA PL|local sovereignty|language war|Ukrainian cloud for companies, also with presence in Poland.|Nube ucraniana para empresas, también con presencia en Polonia.
hosterby|hoster.by|BY|hoster.by|web vps cloud domains|BY|local localpay localsupport|language id foreigncard sanctions|The main Belarusian host and technical administrator of .by. The EU and the US keep sanctions on the country's authorities and some companies.|El principal hosting bielorruso y administrador técnico de .by. La UE y EE. UU. mantienen sanciones sobre autoridades y algunas empresas del país.
selectel|Selectel|RU|selectel.ru|cloud dedicated vps storage domains|RU UZ KZ|local api localpay dedicated|language id foreigncard|One of the largest Russian infrastructure providers, with its own data centres.|Uno de los proveedores de infraestructura más grandes de Rusia, con datacenters propios.
timeweb|Timeweb Cloud|RU|timeweb.cloud|cloud vps dedicated storage domains|RU KZ NL DE|api hourly lowcost localpay|id foreigncard|Friendly panel with locations in Russia, Kazakhstan and Europe.|Panel amigable con ubicaciones en Rusia, Kazajistán y Europa.
yandex|Yandex Cloud|RU|yandex.cloud|cloud storage|RU KZ|api managed scale localpay|complex id foreigncard|Full cloud platform, the closest thing in Russia to the big international ones.|Plataforma de nube completa, lo más parecido en Rusia a las grandes internacionales.
vkcloud|VK Cloud|RU|cloud.vk.com|cloud storage|RU|api managed localpay|language id foreigncard|Cloud of the VK group, for companies.|Nube del grupo VK, para empresas.
cloudru|Cloud.ru|RU|cloud.ru|cloud storage|RU|api managed localpay|language id foreigncard sanctions|Formerly SberCloud, the largest Russian cloud. Its former owner, Sber, is under US and EU sanctions: check before paying.|Antes SberCloud, la nube rusa más grande. Su antiguo dueño, Sber, está bajo sanciones de EE. UU. y la UE: verifica antes de pagar.
ruvds|RUVDS|RU|ruvds.com|vps|RU KZ DE GB CH NL|lowcost simple localpay|id foreigncard|Cheap VPS in many Russian cities and some abroad.|VPS baratos en muchas ciudades rusas y algunas del exterior.
beget|Beget|RU|beget.com|web vps cloud domains|RU KZ LV|simple localpay localsupport|sanctions id foreigncard|Very popular host in Russia. On the EU sanctions list since July 2026: people and companies in the EU may not do business with it.|Hosting muy popular en Rusia. En la lista de sanciones de la UE desde julio de 2026: personas y empresas de la UE no pueden operar con él.
regru|REG.RU|RU|www.reg.ru|domains web vps cloud|RU|localpay localsupport|language id foreigncard|The largest Russian registrar.|El registrador ruso más grande.
nicru|RU-CENTER|RU|www.nic.ru|domains web vps|RU|localpay localsupport|id foreigncard|The oldest Russian registrar, with help pages in English.|El registrador ruso más antiguo, con ayuda en inglés.
firstvds|FirstVDS|RU|firstvds.ru|vps dedicated|RU NL KZ|lowcost localpay|language id foreigncard|Veteran Russian VPS host.|Hosting ruso veterano de VPS.
pskz|PS Cloud Services|KZ|ps.kz|web vps cloud domains|KZ|local localpay localsupport|language|The best-known Kazakh host and registrar.|El hosting y registrador kazajo más conocido.
hosterkz|Hoster.kz|KZ|hoster.kz|web vps domains|KZ|local localpay localsupport|language|Kazakh host and registrar.|Hosting y registrador kazajo.
proservice|Proservice|GE|proservice.ge|web vps domains cloud|GE|local localpay localsupport|language|Georgian host and registrar.|Hosting y registrador georgiano.
turhost|Turhost|TR|www.turhost.com|web vps dedicated domains|TR|local localpay localsupport|language renewal|Turkish host with local servers.|Hosting turco con servidores locales.
natro|Natro|TR|www.natro.com|web vps dedicated domains|TR|local localpay localsupport|language renewal|Large Turkish registrar and host.|Gran registrador y hosting turco.
kamatera|Kamatera|IL|www.kamatera.com|cloud vps|IL US CA GB DE NL SE ES IT HK|hourly global api|usd|Servers with every resource adjustable, by the hour, in many cities.|Servidores con todos los recursos ajustables, por hora, en muchas ciudades.
aeserver|AEserver|AE|www.aeserver.com|domains web vps|AE|local localsupport|expensive|Registrar and host of the United Arab Emirates, strong in .ae.|Registrador y hosting de Emiratos Árabes Unidos, fuerte en .ae.
stccloud|stc cloud|SA|cloud.stc.com.sa|cloud|SA|local sovereignty managed|complex id|Cloud of the Saudi telecom group, for companies and government.|Nube del grupo de telecomunicaciones saudí, para empresas y gobierno.
arvancloud|ArvanCloud|IR|www.arvancloud.ir|cloud storage paas|IR|local localpay|language foreigncard sanctions|Iranian cloud and content network. Sanctioned by the US and the EU, on top of the general embargo.|Nube y red de contenidos iraní. Sancionada por EE. UU. y la UE, además del embargo general.
parspack|ParsPack|IR|parspack.com|vps cloud web domains|IR|local localpay localsupport|language foreigncard sanctions|Iranian host. The US embargo makes paying from abroad practically impossible.|Hosting iraní. El embargo de EE. UU. hace casi imposible pagar desde el exterior.
xneelo|xneelo|ZA|xneelo.co.za|web vps dedicated domains|ZA|local localpay localsupport|fewregions|One of the largest South African hosts, with its own data centres.|Uno de los hostings más grandes de Sudáfrica, con datacenters propios.
afrihost|Afrihost|ZA|www.afrihost.com|web vps domains|ZA|local localpay localsupport|fewregions|South African internet provider and host.|Proveedor de internet y hosting sudafricano.
domainscoza|Domains.co.za|ZA|www.domains.co.za|domains web vps|ZA|local localpay api|fewregions|South African registrar and host.|Registrador y hosting sudafricano.
truehost|Truehost|KE|truehost.com|web vps domains|KE|localpay localsupport lowcost|support|Kenyan host present in several African countries, with mobile payments.|Hosting keniano presente en varios países africanos, con pagos móviles.
whogohost|Go54 (Whogohost)|NG|www.go54.com|web vps domains|NG|localpay localsupport|support|The best-known Nigerian registrar and host.|El registrador y hosting nigeriano más conocido.
genious|Genious|MA|www.genious.net|web vps dedicated domains|MA|local localpay localsupport|fewregions|Moroccan host and registrar.|Hosting y registrador marroquí.
sakura|Sakura Internet|JP|www.sakura.ad.jp|vps cloud dedicated web domains|JP|local localpay sovereignty dedicated|language foreigncard|Veteran Japanese company with its own data centres and part of the government cloud programme. Site and support in Japanese.|Empresa japonesa veterana con datacenters propios y parte del programa de nube del gobierno. Sitio y soporte en japonés.
conoha|ConoHa|JP|www.conoha.jp|vps web domains|JP SG|hourly simple localpay local api|language renewal|Easy VPS of the GMO group, by the hour or with prepaid discounts, with ready-made templates.|VPS fáciles del grupo GMO, por hora o con descuento prepago, con plantillas listas.
xserver|Xserver|JP|www.xserver.ne.jp|web vps domains|JP|local localpay localsupport|language stock|The most used Japanese host. It paused new VPS sign-ups at the end of 2026.|El hosting más usado de Japón. A fines de 2026 pausó las altas de nuevos VPS.
kagoya|KAGOYA|JP|www.kagoya.jp|vps web dedicated|JP|local localpay localsupport|language|Kyoto host with VPS billed by the day.|Hosting de Kioto con VPS que se cobran por día.
onamae|Onamae.com|JP|www.onamae.com|domains web|JP|localpay localsupport|language renewal|The largest Japanese registrar, of the GMO group. Known for many emails and add-ons during checkout.|El registrador japonés más grande, del grupo GMO. Conocido por los muchos correos y adicionales al comprar.
muumuu|Muumuu Domain|JP|muumuu-domain.com|domains|JP|simple localpay|language noservers|Friendly Japanese registrar, linked to the Lolipop host.|Registrador japonés amigable, vinculado al hosting Lolipop.
naver|NAVER Cloud|KR|www.ncloud.com|cloud storage|KR JP SG US DE|api managed local sovereignty|complex id|Cloud of South Korea's main portal.|Nube del principal portal de Corea del Sur.
cafe24|Cafe24|KR|hosting.cafe24.com|web vps dedicated domains|KR|local localpay localsupport|language id|Large Korean host, known for online shops.|Gran hosting coreano, conocido por tiendas en línea.
gabia|Gabia|KR|www.gabia.com|domains web cloud|KR|local localpay localsupport|language id|The best-known Korean registrar.|El registrador coreano más conocido.
alibaba|Alibaba Cloud|CN|www.alibabacloud.com|cloud vps storage domains|CN HK SG JP KR ID MY TH PH AE SA DE GB US MX|api global managed scale|complex icp id|The largest Asian cloud, with an international site separate from the Chinese one.|La nube asiática más grande, con un sitio internacional separado del chino.
tencent|Tencent Cloud|CN|www.tencentcloud.com|cloud vps storage domains|CN HK SG JP KR ID TH DE US BR SA|api global managed scale lowcost|complex icp id|Second Chinese cloud with an international version. Lighthouse is its simple VPS.|Segunda nube china con versión internacional. Lighthouse es su VPS simple.
huawei|Huawei Cloud|CN|www.huaweicloud.com|cloud storage|CN HK SG TH ID MX BR CL ZA SA TR IE|api global managed scale|complex icp id sanctions|Broad presence in Latin America, Africa and Asia. The US restricts trade with the company.|Amplia presencia en América Latina, África y Asia. EE. UU. restringe el comercio con la empresa.
hicloud|HiNet hicloud|TW|hicloud.hinet.net|cloud|TW|local localpay sovereignty|language|Cloud of Chunghwa Telecom, Taiwan's main operator.|Nube de Chunghwa Telecom, el principal operador de Taiwán.
e2e|E2E Cloud|IN|www.e2enetworks.com|cloud dedicated storage|IN|local localpay api hourly|fewregions|Indian cloud, strong in machines with graphics cards.|Nube india, fuerte en máquinas con placas gráficas.
bigrock|BigRock|IN|www.bigrock.in|domains web vps|IN|localpay localsupport|renewal|Large Indian registrar.|Gran registrador indio.
utho|Utho|IN|utho.com|cloud vps|IN US DE|lowcost hourly localpay api|support|Indian cloud with low prices.|Nube india de precios bajos.
hosterpk|HosterPK|PK|hosterpk.com|web vps domains|PK US|localpay localsupport|support|Pakistani host with local payment.|Hosting pakistaní con pago local.
exonhost|ExonHost|BD|www.exonhost.com|web vps domains|BD US|localpay localsupport|support|Bangladeshi host with local payment.|Hosting de Bangladés con pago local.
viettelidc|Viettel IDC|VN|viettelidc.com.vn|cloud vps dedicated domains|VN|local localpay sovereignty|language id|Data centres of Vietnam's largest operator.|Datacenters del operador más grande de Vietnam.
bizfly|Bizfly Cloud|VN|bizflycloud.vn|cloud vps|VN|local localpay hourly|language|Vietnamese cloud with simple servers.|Nube vietnamita con servidores simples.
vietnix|Vietnix|VN|vietnix.vn|vps web dedicated domains|VN|local localpay ddos localsupport|language|Vietnamese VPS host with protection against attacks.|Hosting vietnamita de VPS con protección contra ataques.
nipa|NIPA Cloud|TH|nipa.cloud|cloud|TH|local localpay sovereignty hourly|fewregions|Thai public cloud built on open source.|Nube pública tailandesa basada en código abierto.
idcloudhost|IDCloudHost|ID|idcloudhost.com|cloud vps web domains|ID SG|local localpay hourly localsupport|language|Indonesian cloud with adjustable servers.|Nube indonesia con servidores ajustables.
biznetgio|Biznet Gio|ID|www.biznetgio.com|cloud vps dedicated domains|ID|local localpay localsupport|language|Cloud of the Indonesian operator Biznet.|Nube del operador indonesio Biznet.
domainesia|DomaiNesia|ID|www.domainesia.com|domains web vps|ID SG|localpay localsupport|language|Indonesian registrar and host.|Registrador y hosting indonesio.
exabytes|Exabytes|MY|www.exabytes.com|web vps dedicated domains|MY SG ID|local localpay localsupport|renewal|Malaysian group present in several countries of Southeast Asia.|Grupo malasio presente en varios países del sudeste asiático.
shinjiru|Shinjiru|MY|www.shinjiru.com|vps dedicated web domains|MY|privacyfirst local|expensive|Malaysian host focused on privacy.|Hosting malasio enfocado en privacidad.
dotph|dotPH|PH|dot.ph|domains web|PH|local|expensive noservers|Official registry of .ph.|Registro oficial de .ph.
binarylane|BinaryLane|AU|www.binarylane.com.au|vps|AU SG US|local localpay hourly simple api|fewregions|Australian VPS with clear prices in Australian dollars.|VPS australianos con precios claros en dólares australianos.
ventraip|VentraIP|AU|ventraip.com.au|web vps domains|AU|local localpay localsupport|fewregions|Large Australian host with local support.|Gran hosting australiano con soporte local.
catalyst|Catalyst Cloud|NZ|catalystcloud.nz|cloud storage|NZ|local localpay sovereignty api hourly|expensive|New Zealand cloud built on open source, with data under local law.|Nube neozelandesa de código abierto, con datos bajo la ley local.
sitehost|SiteHost|NZ|sitehost.nz|vps cloud dedicated domains|NZ AU|local localpay managed localsupport|expensive|New Zealand host with container servers.|Hosting neozelandés con servidores de contenedores.
`;

export interface CheckedPrice {
  provider: string;
  plan: string;
  cpu: number;
  memory: number; // GB
  disk: number; // GB
  amount: number; // per month
  currency: string;
  renewal?: number; // per month, when it changes
  term?: number; // months that must be paid at the first price
  taxed?: boolean;
  note?: 'annual' | 'stock';
  source: string;
  at: string; // when the source was checked or dated
}
export const checkedPrices: CheckedPrice[] = [
  {
    provider: 'hetzner',
    plan: 'CX23 (+ IPv4)',
    cpu: 2,
    memory: 4,
    disk: 40,
    amount: 5.49,
    currency: 'EUR',
    note: 'stock',
    source: 'https://docs.hetzner.com/general/infrastructure-and-availability/price-adjustment/',
    at: '2026-10-20',
  },
  {
    provider: 'hetzner',
    plan: 'CAX11 ARM (+ IPv4)',
    cpu: 2,
    memory: 4,
    disk: 40,
    amount: 5.99,
    currency: 'EUR',
    note: 'stock',
    source: 'https://docs.hetzner.com/general/infrastructure-and-availability/price-adjustment/',
    at: '2026-10-20',
  },
  {
    provider: 'hostinger',
    plan: 'KVM 1',
    cpu: 1,
    memory: 4,
    disk: 50,
    amount: 6.49,
    currency: 'USD',
    renewal: 11.99,
    term: 24,
    source: 'https://learnwithhasan.com/vps-providers/hostinger-vps/',
    at: '2026-08-03',
  },
  {
    provider: 'contabo',
    plan: 'Cloud VPS 4',
    cpu: 4,
    memory: 8,
    disk: 100,
    amount: 6.84,
    currency: 'USD',
    source: 'https://getdeploying.com/contabo-vs-hostinger',
    at: '2026-12-17',
  },
  {
    provider: 'contabo',
    plan: 'Cloud VPS 6',
    cpu: 6,
    memory: 12,
    disk: 0,
    amount: 8.87,
    currency: 'USD',
    source: 'https://getdeploying.com/contabo-vs-hostinger',
    at: '2026-12-17',
  },
  {
    provider: 'digitalocean',
    plan: 'Basic 1 GiB',
    cpu: 1,
    memory: 1,
    disk: 25,
    amount: 6,
    currency: 'USD',
    source: 'https://computingforgeeks.com/how-to-select-best-linux-vps-hosting/',
    at: '2026-12-31',
  },
  {
    provider: 'sakura',
    plan: 'VPS 1 GB',
    cpu: 0,
    memory: 1,
    disk: 0,
    amount: 807,
    currency: 'JPY',
    term: 12,
    note: 'annual',
    source: 'https://atsoho.com/apps/compare/conoha-vps-vs-sakura-vps',
    at: '2026-07-28',
  },
  {
    provider: 'sakura',
    plan: 'VPS 4 GB',
    cpu: 0,
    memory: 4,
    disk: 0,
    amount: 3227,
    currency: 'JPY',
    term: 12,
    note: 'annual',
    source: 'https://atsoho.com/apps/compare/conoha-vps-vs-sakura-vps',
    at: '2026-07-28',
  },
  {
    provider: 'neolo',
    plan: 'VPS 1',
    cpu: 1,
    memory: 2,
    disk: 20,
    amount: 15000,
    currency: 'ARS',
    source: 'https://www.neolo.com/argentina/vps-hosting',
    at: '2026-12-31',
  },
  {
    provider: 'oracle',
    plan: 'Always Free A1 (ARM)',
    cpu: 2,
    memory: 12,
    disk: 200,
    amount: 0,
    currency: 'USD',
    source: 'https://infoq.com/news/2026/07/oracle-cloud-free-tier-limits/',
    at: '2026-07-22',
  },
];

// Yearly prices of official registries that Kumo cannot read by itself.
export const checkedDomains = [
  {
    tld: 'com.ar',
    provider: 'nicar',
    registration: 8500,
    renewal: 8500,
    currency: 'ARS',
    source:
      'https://www.iprofesional.com/tecnologia/397387-cual-es-el-costo-de-registrar-un-dominio-en-internet-en-argentina',
    at: '2026-07-16',
  },
  {
    tld: 'net.ar',
    provider: 'nicar',
    registration: 8500,
    renewal: 8500,
    currency: 'ARS',
    source:
      'https://www.iprofesional.com/tecnologia/397387-cual-es-el-costo-de-registrar-un-dominio-en-internet-en-argentina',
    at: '2026-07-16',
  },
  {
    tld: 'ar',
    provider: 'nicar',
    registration: 25500,
    renewal: 25500,
    currency: 'ARS',
    source:
      'https://www.iprofesional.com/tecnologia/397387-cual-es-el-costo-de-registrar-un-dominio-en-internet-en-argentina',
    at: '2026-07-16',
  },
];

export interface Fact {
  about: string; // provider id or country code
  en: string;
  es: string;
  source: string;
  at: string;
}
export const facts: Fact[] = [
  {
    about: 'hetzner',
    en: 'New orders cost more since 15 June 2026; existing servers kept their price.',
    es: 'Los pedidos nuevos cuestan más desde el 15 de junio de 2026; los servidores existentes conservaron su precio.',
    source: 'https://docs.hetzner.com/general/infrastructure-and-availability/price-adjustment/',
    at: '2026-06-15',
  },
  {
    about: 'hetzner',
    en: 'Its cheapest plans (CX and CAX) could not be ordered in several checks between September and October 2026.',
    es: 'Sus planes más baratos (CX y CAX) no se podían pedir en varias revisiones entre septiembre y octubre de 2026.',
    source: 'https://www.bitdoze.com/hetzner-cloud-cost-optimized-plans/',
    at: '2026-10-20',
  },
  {
    about: 'oracle',
    en: 'The free ARM allowance was cut in half in June 2026, to 2 cores and 12 GB. Machines above it were being disabled from August.',
    es: 'La capa gratuita ARM se redujo a la mitad en junio de 2026: 2 núcleos y 12 GB. Desde agosto se deshabilitaban las máquinas que la superan.',
    source: 'https://infoq.com/news/2026/07/oracle-cloud-free-tier-limits/',
    at: '2026-08-18',
  },
  {
    about: 'oracle',
    en: 'Free machines that stay almost idle for 7 days can be reclaimed by Oracle.',
    es: 'Oracle puede recuperar las máquinas gratuitas que pasan 7 días casi sin uso.',
    source: 'https://docs.oracle.com/iaas/Content/FreeTier/resourceref.htm',
    at: '2026-12-31',
  },
  {
    about: 'xserver',
    en: 'It stopped accepting new orders for its 2 to 64 GB VPS on 28 December 2026 and plans to resume on 1 March 2027.',
    es: 'Dejó de aceptar pedidos nuevos de VPS de 2 a 64 GB el 28 de diciembre de 2026 y prevé reabrir el 1 de marzo de 2027.',
    source: 'https://myforex.com/ja/news/myf26122501.html',
    at: '2026-12-25',
  },
  {
    about: 'beget',
    en: 'Added to the EU sanctions list by Implementing Regulation 2026/1843 of 23 July 2026.',
    es: 'Agregada a la lista de sanciones de la UE por el Reglamento de Ejecución 2026/1843, del 23 de julio de 2026.',
    source: 'https://eur-lex.europa.eu/eli/reg_impl/2026/1843',
    at: '2026-07-23',
  },
  {
    about: 'hostinger',
    en: 'KVM 1 went from $6.49 to about $11.99 a month on renewal, with 24 months paid in advance.',
    es: 'KVM 1 pasaba de US$ 6,49 a unos US$ 11,99 por mes al renovar, con 24 meses pagados por adelantado.',
    source: 'https://learnwithhasan.com/vps-providers/hostinger-vps/',
    at: '2026-08-03',
  },
  {
    about: 'donweb',
    en: 'Its blog announced Cloud Server from ARS 5,164 a month with VAT, as a first-purchase offer.',
    es: 'Su blog anunciaba Cloud Server desde $ 5.164 por mes con IVA, como oferta de primera compra.',
    source: 'https://blog.donweb.com/mejores-vps-argentina-comparativa-precios/',
    at: '2026-12-18',
  },
  {
    about: 'homepl',
    en: 'None of the locations shown for its Linux VPS was in Poland.',
    es: 'Ninguna de las ubicaciones que mostraba para sus VPS Linux estaba en Polonia.',
    source: 'https://www.ssdnodes.com/learn/lang/pl/vps-providers-in-poland-compared',
    at: '2026-12-31',
  },
  {
    about: 'RU',
    en: 'Since December 2023, hosting can only be provided to customers who have been identified.',
    es: 'Desde diciembre de 2023 solo se puede dar hosting a clientes identificados.',
    source: 'https://nic.ru/help/identification-of-hosting-owners_12018.html',
    at: '2023-12-01',
  },
  {
    about: 'RU',
    en: 'Visa and Mastercard stopped operating in the country in March 2022, so paying from abroad depends on each company.',
    es: 'Visa y Mastercard dejaron de operar en el país en marzo de 2022, así que pagar desde el exterior depende de cada empresa.',
    source: 'https://www.pravda.com.ua/eng/articles/2026/09/21/8054383/index.amp',
    at: '2026-09-21',
  },
];
