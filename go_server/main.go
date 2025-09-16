package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"io/ioutil"
	"log"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	_ "github.com/denisenkom/go-mssqldb"
	"github.com/joho/godotenv"
)

type ChatRequest struct {
	Query string `json:"query"`
	SessionID string `json:"sessionId"`
	Correo string `json:"correo"`
}

type ChatMessage struct {
    Role    string `json:"role"`  
    Content string `json:"content"`
}

type LeadRequest struct {
	SessionID string `json:"sessionId"`
	Email     string `json:"email"`
	Source    string `json:"source"`
}

type GeoIPResponse struct {
    Country    string `json:"country"`
    RegionName string `json:"regionName"`
    City       string `json:"city"`
}


type PineconeQuery struct {
	TopK            int       `json:"topK"`
	IncludeMetadata bool      `json:"includeMetadata"`
	Namespace       string    `json:"namespace"`
	Vector          []float32 `json:"vector"`
}

type PineconeMatch struct {
	Score    float64               `json:"score"`
	Metadata map[string]interface{} `json:"metadata"`
}

type PineconeResponse struct {
	Matches []PineconeMatch `json:"matches"`
}

var sessionHistory = make(map[string][]ChatMessage)
var db *sql.DB

func init() {
	var err error
	connString := "sqlserver://CyP_Admin:rTxnDFv1GsqnML6LKUbmEh01sgk1KtgQwlP0DveCCEE=@excens.database.windows.net?database=BBDD_Firebase"
	db, err = sql.Open("sqlserver", connString)
	if err != nil {
		log.Fatal("❌ Error conectando a Azure SQL:", err)
	}
}


func main() {
	
	http.HandleFunc("/chat", withCORS(handleChat))
	
	// Nuevo endpoint para leads
	http.HandleFunc("/chat/lead", withCORS(handleLead))	
	fmt.Println("🟢 Servidor corriendo en http://localhost:443")
	fmt.Println("📍 Endpoints disponibles:")
	fmt.Println("   - POST /chat")
	fmt.Println("   - POST /chat/lead")
	
	port := os.Getenv("PORT")
	if port == "" {
    port = "8080" // fallback local
	}
	http.ListenAndServe(":"+port, nil)

}

func withCORS(h http.HandlerFunc) http.HandlerFunc {
    return func(w http.ResponseWriter, r *http.Request) {
        w.Header().Set("Access-Control-Allow-Origin", "*")
        w.Header().Set("Access-Control-Allow-Methods", "POST, GET, OPTIONS, PUT, DELETE")
        w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Session-ID")
        w.Header().Set("Access-Control-Expose-Headers", "X-Session-ID")
        
        if r.Method == "OPTIONS" {
            w.WriteHeader(http.StatusOK)
            return
        }
        
        h.ServeHTTP(w, r)
    }
}

func handleLead(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		http.Error(w, "Método no permitido. Usa POST", http.StatusMethodNotAllowed)
		return
	}

	var leadReq LeadRequest
	err := json.NewDecoder(r.Body).Decode(&leadReq)
	if err != nil {
		http.Error(w, "Error leyendo JSON", http.StatusBadRequest)
		return
	}

		fmt.Printf("📧 Lead recibido - Email: %s, SessionID: %s, Source: %s\n", 
			leadReq.Email, leadReq.SessionID, leadReq.Source)
	
	}



func getIP(r *http.Request) string {
    // Headers a revisar en orden de prioridad para Azure
    headers := []string{
        "CF-Connecting-IP",     // Cloudflare
        "True-Client-IP",       // Akamai y otros
        "X-Real-IP",           // Nginx proxy
        "X-Forwarded-For",     // Standard header
        "X-Client-IP",         // Apache mod_proxy
        "X-Forwarded",         // Rare
        "X-Cluster-Client-IP", // Cluster environments
        "Forwarded-For",       // RFC 7239
        "Forwarded",           // RFC 7239
    }

    // Revisar cada header
    for _, header := range headers {
        ip := r.Header.Get(header)
        if ip != "" {
            // Si hay múltiples IPs separadas por coma, tomar la primera
            if strings.Contains(ip, ",") {
                ip = strings.TrimSpace(strings.Split(ip, ",")[0])
            }
            
            // Verificar que sea una IP válida y no privada
            if isValidPublicIP(ip) {
                fmt.Printf("🌐 IP detectada desde header %s: %s\n", header, ip)
                return ip
            }
        }
    }

    // Fallback: usar RemoteAddr
    ip, _, err := net.SplitHostPort(r.RemoteAddr)
    if err != nil {
        ip = r.RemoteAddr
    }
    
    fmt.Printf("🌐 IP desde RemoteAddr: %s\n", ip)
    return ip
}

// Nueva función para validar IPs públicas
func isValidPublicIP(ip string) bool {
    parsedIP := net.ParseIP(ip)
    if parsedIP == nil {
        return false
    }

    // Verificar que no sea una IP privada
    if parsedIP.IsLoopback() || parsedIP.IsPrivate() || parsedIP.IsMulticast() {
        return false
    }

    // Verificar rangos privados adicionales
    private := []string{
        "10.0.0.0/8",
        "172.16.0.0/12",
        "192.168.0.0/16",
        "127.0.0.0/8",
        "169.254.0.0/16", // Link-local
        "::1/128",        // IPv6 loopback
        "fc00::/7",       // IPv6 private
        "fe80::/10",      // IPv6 link-local
    }

    for _, cidr := range private {
        _, subnet, _ := net.ParseCIDR(cidr)
        if subnet != nil && subnet.Contains(parsedIP) {
            return false
        }
    }

    return true
}

// Función mejorada para geolocalización con mejor manejo de errores
func getGeoLocation(ip string) GeoIPResponse {
    var geo GeoIPResponse
    
    // Verificar que la IP no esté vacía
    if ip == "" || ip == "::1" || ip == "127.0.0.1" {
        fmt.Println("⚠️ IP local detectada, no se puede geolocalizar")
        return geo
    }

    url := fmt.Sprintf("http://ip-api.com/json/%s", ip)
    fmt.Printf("🌍 Consultando geolocalización para IP: %s\n", ip)

    // Crear cliente HTTP con timeout
    client := &http.Client{
        Timeout: 5 * time.Second,
    }

    resp, err := client.Get(url)
    if err != nil {
        fmt.Println("❌ Error en consulta GeoIP:", err)
        return geo
    }
    defer resp.Body.Close()

    // Leer respuesta completa para debug
    body, err := ioutil.ReadAll(resp.Body)
    if err != nil {
        fmt.Println("❌ Error leyendo respuesta GeoIP:", err)
        return geo
    }

    // Debug: mostrar respuesta completa
    fmt.Printf("🔍 Respuesta GeoIP: %s\n", string(body))

    // Parsear JSON
    err = json.Unmarshal(body, &geo)
    if err != nil {
        fmt.Println("❌ Error parseando JSON GeoIP:", err)
        return geo
    }

    fmt.Printf("✅ Geolocalización: País=%s, Región=%s, Ciudad=%s\n", 
        geo.Country, geo.RegionName, geo.City)

    return geo
}

// Función adicional para debug de headers
func debugHeaders(r *http.Request) {
    fmt.Println("🔍 Headers de la petición:")
    for name, values := range r.Header {
        if strings.Contains(strings.ToLower(name), "ip") || 
           strings.Contains(strings.ToLower(name), "forward") ||
           strings.Contains(strings.ToLower(name), "client") {
            fmt.Printf("   %s: %v\n", name, values)
        }
    }
    fmt.Printf("   RemoteAddr: %s\n", r.RemoteAddr)
}

func splitResponse(response string) []string {
	if strings.Contains(response, "|||SPLIT|||") {
		parts := strings.Split(response, "|||SPLIT|||")
		var cleanParts []string
		for _, part := range parts {
			clean := strings.TrimSpace(part)
			if clean != "" {
				cleanParts = append(cleanParts, clean)
			}
		}
		return cleanParts
	}
	return []string{strings.TrimSpace(response)}
}


func handleChat(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		http.Error(w, "Método no permitido. Usa POST", http.StatusMethodNotAllowed)
		return
	}

	// 🔍 Debug headers para diagnosticar problema de IP
	debugHeaders(r)

	// 🔄 Recargar .env en cada petición
	err := godotenv.Overload("./.env")
	if err != nil {
		fmt.Println("❌ No se pudo recargar .env:", err)
	}

	// Obtener prompt actualizado desde el .env
	prompt := os.Getenv("SYSTEM_PROMPT")
	fmt.Println("📥 Prompt cargado:", prompt)

	var chatReq ChatRequest
	err = json.NewDecoder(r.Body).Decode(&chatReq)
	if err != nil {
		http.Error(w, "Error leyendo JSON", http.StatusBadRequest)
		return
	}

	sessionID := chatReq.SessionID
	if sessionID == "" {
		sessionID = "default"
	}

	fmt.Println("📥 Mensaje recibido:", chatReq.Query)
	history := sessionHistory[sessionID]

	// Guardar el nuevo mensaje del usuario
	history = append(history, ChatMessage{
		Role:    "user",
		Content: chatReq.Query,
	})
	fmt.Printf("🧾 Historial para %s: %d mensajes\n", sessionID, len(history))
	fmt.Printf("📨 Recibido - sessionID: %s, correo: %s, pregunta: %s\n", sessionID, chatReq.Correo, chatReq.Query)

	embedding, err := getEmbedding(chatReq.Query)
	if err != nil {
		http.Error(w, "Error generando embedding: "+err.Error(), http.StatusInternalServerError)
		return
	}

	fmt.Println("📊 Embedding generado. Consultando Pinecone...")

	matches, err := queryPinecone(embedding)
	if err != nil {
		http.Error(w, "Error consultando Pinecone: "+err.Error(), http.StatusInternalServerError)
		return
	}

	fmt.Printf("✅ %d coincidencias recibidas.\n", len(matches))

	var contextChunks []string
	for _, match := range matches {
		if text, ok := match.Metadata["text"].(string); ok {
			contextChunks = append(contextChunks, text)
		}
	}

	respuesta, err := askGPT(chatReq.Query, contextChunks, history, prompt)
	if err != nil {
		http.Error(w, "Error generando respuesta con GPT: "+err.Error(), http.StatusInternalServerError)
		return
	}

	// 🧩 Dividir la respuesta en partes si contiene el marcador
	messages := splitResponse(respuesta)

	// Guardar cada parte como respuesta del asistente
	for _, msg := range messages {
		history = append(history, ChatMessage{
			Role:    "assistant",
			Content: msg,
		})
	}

	// Limitar historial a los últimos 10 mensajes
	if len(history) > 10 {
		history = history[len(history)-10:]
	}
	sessionHistory[sessionID] = history

	// 🌍 Obtener geolocalización para guardar en SQL con logging mejorado
	ip := getIP(r)
	fmt.Printf("🎯 IP final detectada: %s\n", ip)
	
	geo := getGeoLocation(ip)
	fmt.Printf("🌍 Datos de geolocalización obtenidos: País=%s, Región=%s, Ciudad=%s\n", 
		geo.Country, geo.RegionName, geo.City)
	
	fullResponse := strings.Join(messages, " ")

	// 💾 Guardar en base de datos con más logging
	fmt.Printf("💾 Guardando en BD - IP: %s, País: %s, Región: %s, Ciudad: %s\n", 
		ip, geo.Country, geo.RegionName, geo.City)

	_, err = db.Exec(`
		INSERT INTO ChatBotChat (
			Timestamp, SessionID, IP, Country, Region, City, Pregunta, Respuesta, Correo
		) VALUES (
			@timestamp, @sessionID, @ip, @country, @region, @city, @pregunta, @respuesta, @correo
		)`,
		sql.Named("timestamp", time.Now()),
		sql.Named("sessionID", sessionID),
		sql.Named("ip", ip),
		sql.Named("country", geo.Country),
		sql.Named("region", geo.RegionName),
		sql.Named("city", geo.City),
		sql.Named("pregunta", chatReq.Query),
		sql.Named("respuesta", fullResponse),
		sql.Named("correo", chatReq.Correo),
	)

	if err != nil {
		log.Printf("❌ Error al guardar en SQL: %v\n", err)
		log.Printf("❌ Datos que se intentaron guardar: IP=%s, País=%s, Región=%s, Ciudad=%s\n", 
			ip, geo.Country, geo.RegionName, geo.City)
	} else {
		log.Printf("✅ Guardado exitoso en BD: %d partes, IP: %s, País: %s\n", 
			len(messages), ip, geo.Country)
	}

	// ✅ Enviar al frontend como array de mensajes
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"respuesta": messages[0],       // Primer bloque
		"messages":  messages,          // Todos los bloques
		"hasMore":   len(messages) > 1, // Indica al frontend que hay más
		"total":     len(messages),
	})
}


func getEmbedding(text string) ([]float32, error) {
	apiKey := os.Getenv("OPENAI_API_KEY")
	if apiKey == "" {
		return nil, fmt.Errorf("OPENAI_API_KEY no está definido")
	}

	// Crear payload
	payload := map[string]interface{}{
		"input": text,
		"model": "text-embedding-3-small",
	}
	jsonData, _ := json.Marshal(payload)

	// Crear solicitud a OpenAI
	req, _ := http.NewRequest("POST", "https://api.openai.com/v1/embeddings", bytes.NewBuffer(jsonData))
	req.Header.Set("Authorization", "Bearer "+apiKey)
	req.Header.Set("Content-Type", "application/json")

	// Hacer solicitud
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	// Leer respuesta
	body, _ := ioutil.ReadAll(resp.Body)

	// Parsear JSON
	var response struct {
		Data []struct {
			Embedding []float32 `json:"embedding"`
		} `json:"data"`
	}
	json.Unmarshal(body, &response)

	if len(response.Data) == 0 {
		return nil, fmt.Errorf("embedding vacío")
	}
	return response.Data[0].Embedding, nil
}

func queryPinecone(vector []float32) ([]PineconeMatch, error) {
	pineconeApiKey := os.Getenv("PINECONE_API_KEY")
	pineconeIndexURL := os.Getenv("PINECONE_INDEX_URL")
	namespace := "web-cyp"

	payload := PineconeQuery{
		TopK:            5,
		IncludeMetadata: true,
		Namespace:       namespace,
		Vector:          vector,
	}

	jsonData, _ := json.Marshal(payload)
	req, _ := http.NewRequest("POST", pineconeIndexURL+"/query", bytes.NewBuffer(jsonData))
	req.Header.Set("Api-Key", pineconeApiKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, _ := ioutil.ReadAll(resp.Body)

	var pineconeResp PineconeResponse
	err = json.Unmarshal(body, &pineconeResp)
	if err != nil {
		return nil, fmt.Errorf("error parseando respuesta de Pinecone: %v", err)
	}

	return pineconeResp.Matches, nil
}

func askGPT(query string, contextChunks []string, history []ChatMessage, systemPrompt string) (string, error) {
    apiKey := os.Getenv("OPENAI_API_KEY")
    if apiKey == "" {
        return "", fmt.Errorf("OPENAI_API_KEY no está definido")
    }

    // Construir contexto con los chunks
    context := ""
    for _, chunk := range contextChunks {
        context += chunk + "\n---\n"
    }

    // Inicializar mensajes con system prompt y contexto
   combinedSystem := fmt.Sprintf("%s\n\nContexto de la base de conocimientos:\n%s", systemPrompt, context)

	messages := []map[string]string{
		{"role": "system", "content": combinedSystem},
	}


    // Añadir historial de conversación (ya incluye la pregunta actual)
    // Solo incluir los últimos mensajes para no sobrecargar el contexto
    startIndex := 0
    if len(history) > 6 { // Máximo 6 mensajes de historial (3 intercambios)
        startIndex = len(history) - 6
    }
    
    for i := startIndex; i < len(history); i++ {
        messages = append(messages, map[string]string{
            "role":    history[i].Role,
            "content": history[i].Content,
        })
    }

    payload := map[string]interface{}{
        "model":             "gpt-4o",
        "messages":          messages,
        "temperature":       0.2,
        "frequency_penalty": 0.5,
        "max_tokens":        1000, // Limitar respuesta
    }
	
	fmt.Println("🧠 SYSTEM MESSAGE COMPLETO:\n", combinedSystem)

    jsonData, _ := json.Marshal(payload)
    req, _ := http.NewRequest("POST", "https://api.openai.com/v1/chat/completions", bytes.NewBuffer(jsonData))
    req.Header.Set("Authorization", "Bearer "+apiKey)
    req.Header.Set("Content-Type", "application/json")

    resp, err := http.DefaultClient.Do(req)
    if err != nil {
        return "", err
    }
    defer resp.Body.Close()

    body, _ := ioutil.ReadAll(resp.Body)

    var response struct {
        Choices []struct {
            Message struct {
                Content string `json:"content"`
            } `json:"message"`
        } `json:"choices"`
    }
    json.Unmarshal(body, &response)

    if len(response.Choices) == 0 {
        return "", fmt.Errorf("no se recibió respuesta del modelo")
    }
    return response.Choices[0].Message.Content, nil
}

func cleanupOldSessions() {
    // Esta función se puede llamar en un goroutine cada cierto tiempo
    // para limpiar sesiones inactivas y liberar memoria
    for sessionID := range sessionHistory {
        // Lógica para determinar si una sesión es antigua
        // Por ejemplo, usar timestamps o contar inactividad
        delete(sessionHistory, sessionID)
    }
}


