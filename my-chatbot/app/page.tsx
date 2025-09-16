"use client"

import { useState, useEffect, useRef } from "react"
import { ThemeProvider, useTheme } from "next-themes"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Moon, Sun } from "lucide-react"
import { motion } from "framer-motion"
import ReactMarkdown from "react-markdown"
import { Inter } from "next/font/google"

// Componente principal que envuelve todo con ThemeProvider
export default function ChatbotApp() {
  // Detectar tema preferido del sistema o del padre si está en iframe
  const [preferredTheme, setPreferredTheme] = useState<string>("system")

  useEffect(() => {
    // Intentar sincronizar con el tema del padre si estamos en un iframe
    if (window.self !== window.top) {
      // Estamos en un iframe
      const syncTheme = () => {
        try {
          // Escuchar mensajes del padre
          window.addEventListener("message", (event) => {
            if (event.data && event.data.type === "theme-change") {
              setPreferredTheme(event.data.theme)
            }
          })

          // También podemos intentar detectar el tema del padre
          const isDark = window.matchMedia(
            "(prefers-color-scheme: dark)"
          ).matches
          setPreferredTheme(isDark ? "dark" : "light")
        } catch (e) {
          console.log("No se pudo sincronizar el tema con el padre:", e)
        }
      }

      syncTheme()
    }
  }, [])

  return (
    <ThemeProvider attribute='class' defaultTheme={preferredTheme} enableSystem>
      <ChatbotWidget />
    </ThemeProvider>
  )
}

const inter = Inter({ subsets: ["latin"] })

function TypingDots() {
  const [dots, setDots] = useState(".")
  const [visible, setVisible] = useState(false)

  useEffect(() => {
    // Espera 1.5 segundos antes de mostrar "Escribiendo..."
    const timeout = setTimeout(() => {
      setVisible(true)
    }, 1500)

    return () => clearTimeout(timeout)
  }, [])

  useEffect(() => {
    if (!visible) return

    const interval = setInterval(() => {
      setDots((prev) => (prev.length >= 3 ? "." : prev + "."))
    }, 400)

    return () => clearInterval(interval)
  }, [visible])

  if (!visible) return null

  return <span className='italic opacity-70'>Escribiendo{dots}</span>
}

function ChatbotWidget() {
  const [messages, setMessages] = useState<{ sender: string; text: string }[]>(
    []
  )
  const [input, setInput] = useState("")
  const [loading, setLoading] = useState(false)
  const [sessionId, setSessionId] = useState("default")
  const bottomRef = useRef<HTMLDivElement>(null)
  const usefulCount = useRef(0)
  const { theme } = useTheme()
  const correoRef = useRef<string | null>(null)

  // Obtener sessionId desde query param (solo en el cliente)
  useEffect(() => {
    if (typeof window !== "undefined") {
      const sid =
        new URLSearchParams(window.location.search).get("sessionId") ||
        "default"
      setSessionId(sid)
    }
  }, [])

  // Enviar el tema al padre si estamos en un iframe
  useEffect(() => {
    if (typeof window !== "undefined" && window.self !== window.top && theme) {
      try {
        window.parent.postMessage({ type: "theme-update", theme }, "*")
      } catch (e) {
        console.log("No se pudo comunicar con el padre:", e)
      }
    }
  }, [theme])

  useEffect(() => {
    bottomRef.current?.scrollIntoView({ behavior: "smooth" })
  }, [messages])

  useEffect(() => {
    if (sessionId) {
      const saved = localStorage.getItem(`chatHistory-${sessionId}`)
      if (saved) {
        setMessages(JSON.parse(saved))
      } else {
        setMessages([
          {
            sender: "bot",
            text: "👋 ¡Hola! Bienvenido a CYP! Soy tu asistente de CYP y estoy aquí para ayudarte a encontrar lo que necesitas en nuestra web y responder todas tus dudas sobre nuestra empresa.",
          },
        ])
      }
    }
  }, [sessionId])

  const sendMessage = async () => {
    if (!input.trim()) return

    const lowerInput = input.trim().toLowerCase()

    // Extraer correo si existe
    const emailRegex = /[^\s@]+@[^\s@]+\.[^\s@]+/
    const found = input.match(emailRegex)
    if (found) {
      const email = found[0]
      correoRef.current = email

      const userMessage = { sender: "user", text: email }
      const confirmMessage = {
        sender: "bot",
        text: `✅ ¡Perfecto! He guardado tu email: ${email}. Un especialista se pondrá en contacto contigo pronto.`,
      }
      const updatedMessages = [...messages, userMessage, confirmMessage]
      setMessages(updatedMessages)
      localStorage.setItem(
        `chatHistory-${sessionId}`,
        JSON.stringify(updatedMessages)
      )

      // Aquí también hacemos fetch al backend aunque solo sea correo
      try {
        await fetch(
          "https://chatbotcyp-c6e0gtcdg7b0f4hk.westeurope-01.azurewebsites.net/chat",
          {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({
              sessionId,
              query: email,
              correo: correoRef.current,
            }),
          }
        )
      } catch (err) {
        console.error("Error al guardar el correo:", err)
      }

      setInput("")
      return
    }

    // Mensaje normal
    const userMessage = { sender: "user", text: input }
    const updatedMessages = [...messages, userMessage]
    setMessages(updatedMessages)
    localStorage.setItem(
      `chatHistory-${sessionId}`,
      JSON.stringify(updatedMessages)
    )

    setInput("")
    setLoading(true)

    try {
      const res = await fetch(
        "https://chatbotcyp-c6e0gtcdg7b0f4hk.westeurope-01.azurewebsites.net/chat",
        {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({
            sessionId,
            query: input.trim(),
            correo: correoRef.current,
          }),
        }
      )

      const data = await res.json()
      const newBotMessages = (data.messages || [data.respuesta]).map(
        (text: string) => ({
          sender: "bot",
          text: text.replace(/\\n/g, "\n"), // ← Esto garantiza que los saltos se vean bien
        })
      )

      let finalMessages = [...updatedMessages]
      for (const msg of newBotMessages) {
        finalMessages = [...finalMessages, msg]
        setMessages([...finalMessages]) // Actualiza cada paso si quieres efecto progresivo
        await new Promise((r) => setTimeout(r, 1200)) // Delay entre mensajes
      }

      localStorage.setItem(
        `chatHistory-${sessionId}`,
        JSON.stringify(finalMessages)
      )
    } catch (error) {
      console.error("Error al enviar mensaje al backend:", error)
    } finally {
      setLoading(false)
    }
  }

  const handleKeyPress = (e: React.KeyboardEvent<HTMLInputElement>) => {
    if (e.key === "Enter") sendMessage()
  }

  const preprocessMarkdown = (text: string) => {
    let processed = text
      .replace(/\\n/g, "\n") // Saltos reales
      .replace(/(?<!\n)\n?(\d+\.\s)/g, "\n\n$1") // Doble salto antes de listas numeradas
      .replace(/(ver más)\s+(\d+\.)/gi, "$1\n\n$2") // "ver más 2." → separar
      .replace(/([a-záéíóú])\s+(\d+\.)/gi, "$1\n\n$2") // palabras pegadas a números
      .replace(/(\d\.[^\n]+)\n(?=\S)/g, "$1\n\n\n") // salto triple después de última línea de lista si hay texto
      .replace(/\n{4,}/g, "\n\n\n") // evitar más de 3 saltos seguidos
      .replace(/\n\s+/g, "\n") // limpiar espacios al inicio
      .trim()

    return processed
  }

  return (
    <div className='rounded-lg overflow-hidden shadow-lg w-full h-[calc(100vh)] flex flex-col bg-card'>
      {" "}
      {/* Ajusta la altura según necesites */}
      <div className='flex justify-between items-center p-4 border-b'>
        <h1 className='text-xl font-bold'>Alex CYP</h1>
        <ThemeToggle />
      </div>
      <div className='flex-grow overflow-y-auto p-4 space-y-3'>
        {[
          ...messages,
          ...(loading ? [{ sender: "bot", text: "<dots>" }] : []),
        ].map((msg, i) => {
          const isTyping = msg.text === "<dots>"

          return (
            <motion.div
              key={i}
              initial={{ opacity: 0, y: 10 }}
              animate={{ opacity: 1, y: 0 }}
              transition={{ duration: 0.3 }}
              className={`flex items-start gap-2 ${
                msg.sender === "user" ? "justify-end" : "justify-start"
              }`}
            >
              {msg.sender === "bot" && <BotAvatar />}
              <div
                className={`p-3 rounded-md max-w-[80%] whitespace-pre-wrap ${
                  msg.sender === "user"
                    ? "bg-blue-200 dark:bg-blue-800"
                    : "bg-gray-200 dark:bg-gray-700"
                }`}
              >
                <div className='text-ml leading-snug'>
                  {isTyping ? (
                    <TypingDots />
                  ) : (
                    <ReactMarkdown
                      components={{
                        a: ({ node, ...props }) => (
                          <a
                            {...props}
                            className='text-blue-600 dark:text-blue-400 underline hover:opacity-80'
                            target='_blank'
                            rel='noopener noreferrer'
                          />
                        ),
                        p: ({ node, ...props }) => (
                          <p className='mb-2 last:mb-0' {...props} />
                        ),
                        ol: ({ node, ...props }) => (
                          <ol
                            className='list-decimal list-inside mb-2 space-y-1'
                            {...props}
                          />
                        ),
                        ul: ({ node, ...props }) => (
                          <ul
                            className='list-disc list-inside mb-2 space-y-1'
                            {...props}
                          />
                        ),
                        li: ({ node, ...props }) => (
                          <li className='ml-2' {...props} />
                        ),
                        br: () => <br className='h-2' />,
                      }}
                    >
                      {preprocessMarkdown(msg.text)}
                    </ReactMarkdown>
                  )}
                </div>
              </div>
            </motion.div>
          )
        })}
        <div ref={bottomRef} />
      </div>
      <div className='px-4 pt-4 pb-4 border-t'>
        <div className='flex gap-2'>
          <Input
            type='text'
            placeholder='Escribe tu pregunta...'
            value={input}
            onChange={(e) => setInput(e.target.value)}
            onKeyDown={handleKeyPress}
            disabled={loading}
            className='flex-grow'
          />
          <Button onClick={sendMessage} disabled={loading}>
            Enviar
          </Button>
        </div>
      </div>
    </div>
  )
}

// Componente separado para el avatar del bot
function BotAvatar() {
  return (
    <div className='relative w-8 h-8'>
      <img
        src='/avatar_real.png'
        alt='Asistente'
        className='w-8 h-8 rounded-full object-cover border border-gray-300'
      />
      <span className='absolute bottom-0 right-0 w-2.5 h-2.5 bg-green-500 border-2 border-white rounded-full'></span>
    </div>
  )
}

function ThemeToggle() {
  const { theme, setTheme } = useTheme()
  const [mounted, setMounted] = useState(false)

  useEffect(() => {
    setMounted(true)
  }, [])

  if (!mounted) {
    return <div className='w-9 h-9' /> // Placeholder para evitar layout shift
  }

  return (
    <button
      onClick={() => setTheme(theme === "light" ? "dark" : "light")}
      className='p-2 rounded-md hover:bg-muted'
      aria-label={`Cambiar a modo ${theme === "light" ? "oscuro" : "claro"}`}
    >
      {theme === "light" ? <Moon size={20} /> : <Sun size={20} />}
    </button>
  )
}
